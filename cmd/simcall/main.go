// Command simcall pretends to be Twilio, so you can "call" the server by typing.
package main

import (
	"bufio"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/YonAndualem/dubeline/internal/twilio"
)

func main() {
	base := flag.String("server", "http://localhost:8080", "server address")
	from := flag.String("from", "+251900000001", "caller's number, which selects the shop")
	flag.Parse()
	log.SetFlags(0)

	callSid := fmt.Sprintf("CAsim%d", time.Now().UnixNano())
	form := url.Values{"CallSid": {callSid}, "From": {*from}, "To": {"+15550000000"}}
	req, err := http.NewRequest(http.MethodPost, *base+"/voice", strings.NewReader(form.Encode()))
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if token := os.Getenv("TWILIO_AUTH_TOKEN"); token != "" {
		public := strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
		req.Header.Set("X-Twilio-Signature", twilio.Sign(token, public+"/voice", form))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		log.Fatalf("server said %s: %s", res.Status, body)
	}
	var doc twilio.Response
	if err := xml.Unmarshal(body, &doc); err != nil {
		log.Fatalf("bad TwiML: %v\n%s", err, body)
	}

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(*base, "http")+"/relay", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	params := map[string]string{}
	for _, p := range doc.Relay.Params {
		params[p.Name] = p.Value
	}
	send := func(v any) {
		if err := conn.WriteJSON(v); err != nil {
			log.Fatal(err)
		}
	}
	send(map[string]any{"type": "setup", "callSid": callSid, "from": *from, "customParameters": params})
	fmt.Println("Agent:", doc.Relay.Greeting)

	in := bufio.NewScanner(os.Stdin)
	stat, _ := os.Stdin.Stat()
	typed := stat != nil && stat.Mode()&os.ModeCharDevice != 0
	for {
		fmt.Print("You:   ")
		if !in.Scan() {
			fmt.Println()
			return
		}
		if !typed {
			fmt.Println(in.Text())
		}
		if strings.TrimSpace(in.Text()) == "" {
			continue
		}
		send(map[string]any{"type": "prompt", "voicePrompt": in.Text(), "lang": "en-US", "last": true})
		var out struct{ Type, Token string }
		if err := conn.ReadJSON(&out); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Agent:", out.Token)
		if strings.HasSuffix(out.Token, "Goodbye!") {
			if err := conn.ReadJSON(&out); err == nil && out.Type == "end" {
				fmt.Println("(call ended)")
			}
			return
		}
	}
}
