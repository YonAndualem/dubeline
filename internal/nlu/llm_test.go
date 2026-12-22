package nlu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const paidAnswer = `{"choices":[{"message":{"content":"{\"kind\":\"payment\",\"customer\":\"sara\",\"amount_birr\":300}"}}]}`

// models answers the nth request with the nth function; later requests use the last one.
func models(t *testing.T, answers ...http.HandlerFunc) (LLM, *atomic.Int32) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers[min(int(n.Add(1)), len(answers))-1](w, r)
	}))
	t.Cleanup(srv.Close)
	return LLM{BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 2 * time.Second, Backup: 50 * time.Millisecond}, &n
}

func good(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(paidAnswer)) }
func busy(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "busy", http.StatusServiceUnavailable)
}
func slow(w http.ResponseWriter, r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(1500 * time.Millisecond):
	}
}

func TestBackupRequest(t *testing.T) {
	for name, c := range map[string]struct {
		answers []http.HandlerFunc
		want    Kind
		asked   int32
	}{
		"first is good":  {[]http.HandlerFunc{good}, Payment, 1},
		"first is slow":  {[]http.HandlerFunc{slow, good}, Payment, 2},
		"first is busy":  {[]http.HandlerFunc{busy, good}, Payment, 2},
		"both are busy":  {[]http.HandlerFunc{busy}, Unknown, 2}, // the rules do not know this sentence
		"backup is busy": {[]http.HandlerFunc{func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond); good(w, r) }, busy}, Payment, 2},
	} {
		t.Run(name, func(t *testing.T) {
			l, n := models(t, c.answers...)
			start := time.Now()
			in, err := l.Parse(context.Background(), "Sara brought me 300 birr for her debt")
			if err != nil || in.Kind != c.want || n.Load() != c.asked {
				t.Errorf("got %+v, %v after %d requests", in, err, n.Load())
			}
			if d := time.Since(start); d > time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

func TestShopkeeperGaveIsNotAPayment(t *testing.T) {
	if in := parse("I gave Almaz half a kilo of coffee"); in.Kind == Payment {
		t.Errorf("got %+v", in)
	}
	if in := parse("Almaz gave me 50 birr"); in.Kind != Payment || in.Amount != 5000 {
		t.Errorf("got %+v", in)
	}
}
