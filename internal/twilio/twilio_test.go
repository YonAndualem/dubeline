package twilio

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/YonAndualem/dubeline/internal/ledger"
	"github.com/YonAndualem/dubeline/internal/nlu"
)

func start(t *testing.T) (*httptest.Server, func(sig string) *http.Response) {
	h := &Handler{PublicURL: "https://shop.example", AuthToken: "secret", Secret: []byte("k"),
		Store: ledger.NewMemory(), Parser: nlu.Rules{}}
	srv := httptest.NewServer(h.Routes())
	t.Cleanup(srv.Close)
	form := url.Values{"CallSid": {"CA1"}, "From": {"+251900000001"}}
	return srv, func(sig string) *http.Response {
		if sig == "" {
			sig = Sign("secret", "https://shop.example/voice", form)
		}
		req, _ := http.NewRequest("POST", srv.URL+"/voice", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Twilio-Signature", sig)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
}

func dial(t *testing.T, srv *httptest.Server, ticket string) *websocket.Conn {
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/relay", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.WriteJSON(map[string]any{"type": "setup", "callSid": "CA1", "from": "+251900000001",
		"customParameters": map[string]string{"ticket": ticket}})
	return c
}

func TestCall(t *testing.T) {
	srv, post := start(t)
	if res := post("wrong"); res.StatusCode != http.StatusForbidden {
		t.Errorf("bad signature got %d", res.StatusCode)
	}
	var doc Response
	if err := xml.NewDecoder(post("").Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Relay.URL != "wss://shop.example/relay" || len(doc.Relay.Params) != 1 {
		t.Fatalf("twiml: %+v", doc.Relay)
	}

	c := dial(t, srv, doc.Relay.Params[0].Value)
	var out outbound
	// One sentence in two parts, then a key press for yes.
	c.WriteJSON(map[string]any{"type": "prompt", "voicePrompt": "Abebe took bread ", "last": false})
	c.WriteJSON(map[string]any{"type": "prompt", "voicePrompt": "for 50 birr", "last": true})
	if err := c.ReadJSON(&out); err != nil || !strings.Contains(out.Token, "Abebe, bread, 50 birr") {
		t.Fatalf("got %+v, %v", out, err)
	}
	c.WriteJSON(map[string]any{"type": "dtmf", "digit": "1"})
	if err := c.ReadJSON(&out); err != nil || !strings.Contains(out.Token, "now owes 50 birr") {
		t.Fatalf("got %+v, %v", out, err)
	}

	if err := dial(t, srv, "forged").ReadJSON(&out); err == nil {
		t.Error("a forged ticket was accepted")
	}
}
