// Package ledger stores who owes what. Money is always whole santim (1/100 birr).
package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Kind string

const (
	Credit  Kind = "credit"
	Payment Kind = "payment"
)

var ErrNotFound = errors.New("not found")

// Entry is one line in the book. CallID+Turn makes saving it twice harmless.
type Entry struct {
	ID       int64
	Customer string
	Kind     Kind
	Amount   int64
	Item     string
	Quantity float64
	Unit     string
	CallID   string
	Turn     int
	Created  time.Time
	Voided   bool
}

type Balance struct {
	Customer string
	Amount   int64
}

// Store keeps every shop's book separate; shop is the owner's phone number.
type Store interface {
	// Save records an entry and returns the customer's new balance.
	Save(ctx context.Context, shop string, e Entry) (int64, error)
	// Balance returns ErrNotFound for a customer who is not in the book.
	Balance(ctx context.Context, shop, customer string) (int64, error)
	// Balances lists every customer, largest debt first.
	Balances(ctx context.Context, shop string) ([]Balance, error)
	// Recent lists the newest entries first, including undone ones.
	Recent(ctx context.Context, shop string, limit int) ([]Entry, error)
	// LastInCall is the newest entry saved in this call that is not undone.
	LastInCall(ctx context.Context, shop, callID string) (Entry, error)
	// Void undoes an entry but keeps the row, and returns the new balance.
	Void(ctx context.Context, shop string, id int64) (int64, error)
}

// Key is the form of a name used for matching.
func Key(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(name)), " ")
}

func check(e Entry) error {
	if Key(e.Customer) == "" {
		return errors.New("customer is required")
	}
	if e.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	if e.Kind != Credit && e.Kind != Payment {
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
	return nil
}
