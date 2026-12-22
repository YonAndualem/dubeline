package dialog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/YonAndualem/dubeline/internal/ledger"
	"github.com/YonAndualem/dubeline/internal/nlu"
)

// talk checks each reply contains the expected words: said, expected, said, expected...
func talk(t *testing.T, s *Session, lines ...string) {
	t.Helper()
	for i := 0; i < len(lines); i += 2 {
		if got := s.Handle(context.Background(), lines[i]).Text; !strings.Contains(got, lines[i+1]) {
			t.Fatalf("said %q\n got %q\nwant %q", lines[i], got, lines[i+1])
		}
	}
}

func session() *Session {
	return &Session{Shop: "+251900000001", CallID: "CA1", Store: ledger.NewMemory(), Parser: nlu.Rules{}}
}

func TestCreditPaymentUndo(t *testing.T) {
	talk(t, session(),
		"Abebe took 2 kilos of sugar on credit", "How much is that",
		"240 birr", "Abebe, 2 kilos of sugar, 240 birr on credit. Is that right?",
		"yes", "Saved. Abebe now owes 240 birr.",
		"Abebe paid 100 birr", "Abebe paid 100 birr. Is that right?",
		"yes", "Abebe now owes 140 birr",
		"how much does Abebe owe", "Abebe now owes 140 birr",
		"undo", "Remove Abebe's payment of 100 birr?",
		"yes", "Removed. Abebe now owes 240 birr.",
		"no", "Goodbye",
	)
}

func TestNothingSavedWithoutYes(t *testing.T) {
	s := session()
	talk(t, s,
		"Abebe took 2 kilos of sugar for 240 birr", "Is that right?",
		"what a nice day", "Say yes or no",
		"no", "did not save",
		"Abebe took 2 kilos of sugar for 240 birr", "Is that right?",
		"goodbye", "I did not save the last one",
	)
	if book, _ := s.Store.Balances(context.Background(), s.Shop); len(book) != 0 {
		t.Errorf("saved without a yes: %+v", book)
	}
}

func TestCorrections(t *testing.T) {
	talk(t, session(),
		"Abebe took 2 kilos of sugar for 240 birr", "240 birr on credit",
		"no, 250 birr", "250 birr on credit",
		"Sara took 1 kilo of coffee for 600 birr", "Sara, 1 kilo of coffee, 600 birr",
		"yes", "Sara now owes 600 birr",
		"he took 2 kilos of sugar for 100 birr", "Who is it for?",
		"it's Dawit", "Dawit, 2 kilos of sugar, 100 birr",
		"yes", "Dawit now owes 100 birr",
	)
}

func TestSimilarNames(t *testing.T) {
	talk(t, session(),
		"Abebe took bread for 50 birr", "Is that right?",
		"yes", "Saved",
		"Abeba took bread for 30 birr", "Do you mean Abebe?",
		"yes", "Abebe, bread, 30 birr",
		"yes", "Abebe now owes 80 birr",
		"Abeba took bread for 30 birr", "Do you mean Abebe?",
		"no", "Abeba, bread, 30 birr",
		"yes", "Abeba now owes 30 birr",
		"Abeba paid 40 birr", "more than the 30 birr they owe",
		"yes", "You owe Abeba 10 birr",
		"Tigist paid 10 birr", "Tigist is not in your book",
		"who owes me the most", "Abebe owes 80 birr. Nobody else",
	)
}

type broken struct {
	*ledger.Memory
	fail bool
}

func (b *broken) Save(ctx context.Context, shop string, e ledger.Entry) (int64, error) {
	if b.fail {
		return 0, errors.New("database is down")
	}
	return b.Memory.Save(ctx, shop, e)
}

func TestFailedSaveIsNotReportedAsSaved(t *testing.T) {
	s := session()
	b := &broken{ledger.NewMemory(), true}
	s.Store = b
	talk(t, s, "Abebe took bread for 50 birr", "Is that right?", "yes", "could not finish")
	b.fail = false
	talk(t, s, "yes", "Saved. Abebe now owes 50 birr")
}

// stub is a model that misreads everything the same way.
type stub nlu.Intent

func (s stub) Parse(context.Context, string) (nlu.Intent, error) { return nlu.Intent(s), nil }

func TestCorrectionDoesNotDependOnTheModel(t *testing.T) {
	s := session()
	talk(t, s, "Abebe took 2 kilos of sugar for 300 birr", "2 kilos of sugar, 300 birr")
	s.Parser = stub{Kind: nlu.Undo}
	talk(t, s,
		"no it was 350", "Abebe, 2 kilos of sugar, 350 birr on credit. Is that right?",
		"No, I said four hundred birr, not 350.", "400 birr on credit",
	)
}

func TestSpokenUnits(t *testing.T) {
	for want, in := range map[string]nlu.Intent{
		"2 kilos of sugar, ":   {Quantity: 2, Unit: "kilo", Item: "sugar"},
		"0.5 kilo of coffee, ": {Quantity: 0.5, Unit: "kilo", Item: "coffee"},
		"3 loaves of bread, ":  {Quantity: 3, Unit: "loaf", Item: "bread"},
	} {
		if got := describe(in); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
