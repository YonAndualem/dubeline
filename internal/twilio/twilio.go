// Package twilio connects phone calls to the dialog through Conversation Relay:
// Twilio does the speech recognition and the voice, and sends us text.
package twilio

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/YonAndualem/dubeline/internal/dialog"
	"github.com/YonAndualem/dubeline/internal/ledger"
	"github.com/YonAndualem/dubeline/internal/nlu"
)

type Handler struct {
	PublicURL string // https address Twilio calls, without a trailing slash
	AuthToken string // empty turns signature checks off, for local use only
	Secret    []byte // signs the link between the webhook and the WebSocket
	Store     ledger.Store
	Parser    nlu.Parser
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /voice", h.voice)
	mux.HandleFunc("GET /relay", h.relay)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	return mux
}

// Sign computes X-Twilio-Signature for a form webhook.
func Sign(token, fullURL string, form url.Values) string {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(fullURL)
	for _, k := range keys {
		for _, v := range form[k] {
			b.WriteString(k + v)
		}
	}
	m := hmac.New(sha1.New, []byte(token))
	m.Write([]byte(b.String()))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (h *Handler) ticket(callSid, from string) string {
	m := hmac.New(sha256.New, h.Secret)
	m.Write([]byte(callSid + "\n" + from))
	return hex.EncodeToString(m.Sum(nil))
}

type parameter struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type relayNoun struct {
	URL      string      `xml:"url,attr"`
	Greeting string      `xml:"welcomeGreeting,attr"`
	Language string      `xml:"language,attr"`
	DTMF     bool        `xml:"dtmfDetection,attr"`
	Hints    string      `xml:"hints,attr"`
	Params   []parameter `xml:"Parameter"`
}

type Response struct {
	XMLName xml.Name  `xml:"Response"`
	Relay   relayNoun `xml:"Connect>ConversationRelay"`
}

func (h *Handler) voice(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if h.AuthToken != "" {
		want := Sign(h.AuthToken, h.PublicURL+r.URL.RequestURI(), r.PostForm)
		if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Twilio-Signature"))) {
			slog.Warn("rejected a webhook with a bad signature")
			http.Error(w, "bad signature", http.StatusForbidden)
			return
		}
	}
	callSid, from := r.PostForm.Get("CallSid"), r.PostForm.Get("From")
	if callSid == "" || !strings.HasPrefix(from, "+") {
		// A hidden number cannot be matched to a shop's book.
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(xml.Header + `<Response><Say>Please call again with your number showing.</Say></Response>`))
		return
	}

	// The shop's own customer names help the speech recognition.
	hints := []string{"birr", "dube", "kilo", "teff", "berbere", "shiro", "sugar", "oil"}
	if book, err := h.Store.Balances(r.Context(), from); err != nil {
		slog.Error("could not load names", "err", err)
	} else {
		for i, b := range book {
			if i == 50 {
				break
			}
			hints = append(hints, strings.ReplaceAll(b.Customer, ",", " "))
		}
	}
	res := Response{Relay: relayNoun{
		URL:      "wss" + strings.TrimPrefix(h.PublicURL, "https") + "/relay",
		Greeting: dialog.Greeting,
		Language: "en-US",
		DTMF:     true,
		Hints:    strings.Join(hints, ","),
		Params:   []parameter{{"ticket", h.ticket(callSid, from)}},
	}}
	w.Header().Set("Content-Type", "text/xml")
	w.Write([]byte(xml.Header))
	if err := xml.NewEncoder(w).Encode(res); err != nil {
		slog.Error("write twiml", "err", err)
	}
}

type inbound struct {
	Type        string            `json:"type"`
	CallSid     string            `json:"callSid"`
	From        string            `json:"from"`
	Params      map[string]string `json:"customParameters"`
	VoicePrompt string            `json:"voicePrompt"`
	Last        bool              `json:"last"`
	Digit       string            `json:"digit"`
	Description string            `json:"description"`
}

type outbound struct {
	Type  string `json:"type"`
	Token string `json:"token,omitempty"`
	Last  bool   `json:"last,omitempty"`
}

var upgrader = websocket.Upgrader{HandshakeTimeout: 10 * time.Second}

const (
	maxCall = 15 * time.Minute
	perWord = 400 * time.Millisecond
)

func (h *Handler) relay(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(64 << 10)
	ctx, cancel := context.WithTimeout(context.Background(), maxCall)
	defer cancel()

	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var setup inbound
	if err := conn.ReadJSON(&setup); err != nil || setup.Type != "setup" {
		return
	}
	if !hmac.Equal([]byte(setup.Params["ticket"]), []byte(h.ticket(setup.CallSid, setup.From))) {
		slog.Warn("rejected a call with a bad ticket")
		return
	}
	conn.SetReadDeadline(time.Now().Add(maxCall))
	slog.Info("call started", "call", setup.CallSid)
	defer slog.Info("call ended", "call", setup.CallSid)

	s := &dialog.Session{Shop: setup.From, CallID: setup.CallSid, Store: h.Store, Parser: h.Parser}
	var heard strings.Builder
	for {
		var in inbound
		if err := conn.ReadJSON(&in); err != nil {
			return
		}
		var text string
		switch in.Type {
		case "prompt":
			heard.WriteString(in.VoicePrompt)
			if !in.Last {
				continue
			}
			text = heard.String()
			heard.Reset()
		case "dtmf": // keys help in a noisy shop
			switch in.Digit {
			case "1":
				text = "yes"
			case "2":
				text = "no"
			default:
				continue
			}
		case "error":
			slog.Error("twilio reported an error", "call", setup.CallSid, "description", in.Description)
			continue
		default:
			continue
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		reply := s.Handle(ctx, text)
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(outbound{Type: "text", Token: reply.Text, Last: true}); err != nil {
			return
		}
		if reply.End {
			// Leave time for the goodbye to be spoken before hanging up.
			time.Sleep(time.Second + time.Duration(len(strings.Fields(reply.Text)))*perWord)
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			conn.WriteJSON(outbound{Type: "end"})
			return
		}
	}
}
