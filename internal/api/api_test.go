package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/YonAndualem/dubeline/internal/ledger"
)

func TestBook(t *testing.T) {
	store := ledger.NewMemory()
	store.Save(context.Background(), "+251900000001", ledger.Entry{
		Customer: "Abebe", Kind: ledger.Credit, Amount: 24050, Item: "sugar", CallID: "CA1", Turn: 1})
	get := func(auth, shop string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "/api/book", nil)
		req.Header.Set("Authorization", auth)
		req.Header.Set("X-Shop-Phone", shop)
		w := httptest.NewRecorder()
		Book(store, "secret").ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	for _, auth := range []string{"", "Bearer ", "Bearer wrong", "secret"} {
		if code, body := get(auth, "+251900000001"); code != http.StatusUnauthorized || strings.Contains(body, "Abebe") {
			t.Errorf("auth %q: %d %s", auth, code, body)
		}
	}
	if code, _ := get("Bearer secret", ""); code != http.StatusBadRequest {
		t.Errorf("missing shop: %d", code)
	}
	if code, body := get("Bearer secret", "+251900000001"); code != http.StatusOK || !strings.Contains(body, `"santim":24050`) {
		t.Errorf("book: %d %s", code, body)
	}
	if _, body := get("Bearer secret", "+251900000002"); strings.TrimSpace(body) != `{"balances":[],"entries":[]}` {
		t.Errorf("another shop saw: %s", body)
	}
}
