package ledger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMemory(t *testing.T) { testStore(t, NewMemory()) }

// TestPostgres runs when TEST_DATABASE_URL points at a throwaway database.
func TestPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pg, err := OpenPostgres(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	testStore(t, pg)
}

func testStore(t *testing.T, s Store) {
	ctx := context.Background()
	id := fmt.Sprint(time.Now().UnixNano())
	shop, other, call := "+1"+id, "+2"+id, "CA"+id

	save := func(shop string, e Entry, want int64) {
		t.Helper()
		if got, err := s.Save(ctx, shop, e); err != nil || got != want {
			t.Fatalf("save: got %d, %v; want %d", got, err, want)
		}
	}
	save(shop, Entry{Customer: "Abebe", Kind: Credit, Amount: 24000, CallID: call, Turn: 1}, 24000)
	save(shop, Entry{Customer: "Abebe", Kind: Credit, Amount: 24000, CallID: call, Turn: 1}, 24000) // same turn twice
	save(shop, Entry{Customer: " abebe ", Kind: Payment, Amount: 10000, CallID: call, Turn: 2}, 14000)
	save(shop, Entry{Customer: "Sara", Kind: Credit, Amount: 50000, CallID: call, Turn: 3}, 50000)
	save(other, Entry{Customer: "Abebe", Kind: Credit, Amount: 100, CallID: call + "x", Turn: 1}, 100)

	if _, err := s.Save(ctx, shop, Entry{Customer: "Abebe", Kind: Credit, Amount: 0, CallID: call, Turn: 9}); err == nil {
		t.Error("zero amount was accepted")
	}
	if _, err := s.Balance(ctx, shop, "Nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown customer: %v", err)
	}
	book, err := s.Balances(ctx, shop)
	if err != nil || len(book) != 2 || book[0] != (Balance{"Sara", 50000}) || book[1] != (Balance{"Abebe", 14000}) {
		t.Fatalf("balances: %+v, %v", book, err)
	}

	last, err := s.LastInCall(ctx, shop, call)
	if err != nil || last.Customer != "Sara" {
		t.Fatalf("last: %+v, %v", last, err)
	}
	if _, err := s.Void(ctx, other, last.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another shop could undo the entry: %v", err)
	}
	if got, err := s.Void(ctx, shop, last.ID); err != nil || got != 0 {
		t.Fatalf("void: %d, %v", got, err)
	}
	if last, _ = s.LastInCall(ctx, shop, call); last.Customer != "Abebe" || last.Kind != Payment {
		t.Errorf("last after undo: %+v", last)
	}

	recent, err := s.Recent(ctx, shop, 2)
	if err != nil || len(recent) != 2 || recent[0].Customer != "Sara" || !recent[0].Voided ||
		recent[1].Customer != "Abebe" || recent[1].Kind != Payment || recent[1].Voided || recent[1].Created.IsZero() {
		t.Errorf("recent: %+v, %v", recent, err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Save(ctx, shop, Entry{Customer: "Hana", Kind: Credit, Amount: 100, CallID: call, Turn: 100 + i}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got, _ := s.Balance(ctx, shop, "Hana"); got != 2000 {
		t.Errorf("20 saves at once: got %d, want 2000", got)
	}
}
