// Package api lets the dashboard read a shop's book. It never changes anything.
package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/YonAndualem/dubeline/internal/ledger"
)

type balance struct {
	Customer string `json:"customer"`
	Santim   int64  `json:"santim"`
}

type entry struct {
	ID       int64     `json:"id"`
	Customer string    `json:"customer"`
	Kind     string    `json:"kind"`
	Santim   int64     `json:"santim"`
	Item     string    `json:"item"`
	Quantity float64   `json:"quantity"`
	Unit     string    `json:"unit"`
	Created  time.Time `json:"created"`
	Voided   bool      `json:"voided"`
}

type book struct {
	Balances []balance `json:"balances"`
	Entries  []entry   `json:"entries"`
}

const maxEntries = 100

// Book answers with the balances and newest entries of the shop named in the
// X-Shop-Phone header. The phone number is not in the address, so it stays out of logs.
func Book(store ledger.Store, token string) http.Handler {
	want := sha256.Sum256([]byte("Bearer " + token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if token == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		shop := r.Header.Get("X-Shop-Phone")
		if !strings.HasPrefix(shop, "+") {
			http.Error(w, "X-Shop-Phone must be a full number such as +251900000001", http.StatusBadRequest)
			return
		}
		balances, err := store.Balances(r.Context(), shop)
		if err != nil {
			fail(w, err)
			return
		}
		entries, err := store.Recent(r.Context(), shop, maxEntries)
		if err != nil {
			fail(w, err)
			return
		}
		out := book{Balances: []balance{}, Entries: []entry{}}
		for _, b := range balances {
			out.Balances = append(out.Balances, balance{b.Customer, b.Amount})
		}
		for _, e := range entries {
			out.Entries = append(out.Entries, entry{e.ID, e.Customer, string(e.Kind), e.Amount,
				e.Item, e.Quantity, e.Unit, e.Created, e.Voided})
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(out)
	})
}

func fail(w http.ResponseWriter, err error) {
	slog.Error("could not read the book", "err", err)
	http.Error(w, "could not read the book", http.StatusInternalServerError)
}
