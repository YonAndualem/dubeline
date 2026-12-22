// Package dialog runs one phone conversation. Nothing is saved until the caller
// says yes, and every number spoken back comes from the ledger, not from a model.
package dialog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/YonAndualem/dubeline/internal/ledger"
	"github.com/YonAndualem/dubeline/internal/nlu"
)

const Greeting = "Selam! This is Dube Line. Tell me who took something on credit, or who paid you."

const help = "You can say: Abebe took 2 kilos of sugar for 240 birr. Or: Abebe paid 100 birr. " +
	"Or ask: how much does Abebe owe? Say undo to remove the last entry."

type stage int

const (
	idle stage = iota
	needCustomer
	needAmount
	sameName
	confirm
	confirmUndo
)

type Reply struct {
	Text string
	End  bool
}

// Session is one call. It is not safe for concurrent use.
type Session struct {
	Shop, CallID string
	Store        ledger.Store
	Parser       nlu.Parser

	stage   stage
	pending nlu.Intent
	similar string // a known customer whose name sounds like the pending one
	isNew   bool   // the caller said the similar name is someone else
	undoID  int64
	turn    int
}

// Handle answers one sentence from the caller.
func (s *Session) Handle(ctx context.Context, text string) Reply {
	s.turn++
	r, err := s.handle(ctx, text)
	if err != nil {
		slog.Error("turn failed", "call", s.CallID, "err", err)
		return Reply{Text: "Sorry, I had a problem and could not finish that. Please try again."}
	}
	return r
}

func (s *Session) handle(ctx context.Context, text string) (Reply, error) {
	// Short answers to our own question come first.
	switch s.stage {
	case needAmount:
		if a := nlu.BareAmount(text); a > 0 {
			s.pending.Amount = a
			return s.advance(ctx)
		}
	case confirm:
		// Not left to the model, which may take "no, it was 350" for an undo.
		if a := nlu.Correction(text); a > 0 {
			s.pending.Amount = a
			return s.advance(ctx)
		}
	case needCustomer:
		if in, _ := (nlu.Rules{}).Parse(ctx, text); in.Kind == nlu.Unknown {
			if n := nlu.BareName(text); n != "" {
				s.pending.Customer = n
				return s.advance(ctx)
			}
		}
	}

	in, err := s.Parser.Parse(ctx, text)
	if err != nil {
		return Reply{}, err
	}
	switch s.stage {
	case sameName:
		switch in.Kind {
		case nlu.Yes:
			s.pending.Customer, s.similar = s.similar, ""
			return s.advance(ctx)
		case nlu.No:
			s.similar, s.isNew = "", true
			return s.advance(ctx)
		}
	case confirm:
		switch in.Kind {
		case nlu.Yes:
			return s.save(ctx)
		case nlu.No:
			s.reset()
			return say("Okay, I did not save it. Please say it again."), nil
		case nlu.Unknown:
			// "No, 250 birr" corrects the amount.
			if a := nlu.BareAmount(text); a > 0 {
				s.pending.Amount = a
				return s.advance(ctx)
			}
		}
	case confirmUndo:
		switch in.Kind {
		case nlu.Yes:
			return s.undo(ctx)
		case nlu.No:
			s.reset()
			return say("Okay, I kept it. Anything else?"), nil
		}
	}

	switch in.Kind {
	case nlu.Credit, nlu.Payment:
		// "No, it was 250" may come back as an entry without a name: a correction.
		if s.stage == confirm && in.Customer == "" && in.Amount > 0 {
			s.pending.Amount = in.Amount
			return s.advance(ctx)
		}
		s.reset()
		s.pending = in
		return s.advance(ctx)
	case nlu.Balance:
		return s.balance(ctx, in.Customer)
	case nlu.Summary:
		return s.summary(ctx)
	case nlu.Undo:
		return s.askUndo(ctx)
	case nlu.Help:
		return say(help + s.reminder()), nil
	case nlu.Bye:
		return s.bye(), nil
	case nlu.No:
		if s.stage == idle {
			return s.bye(), nil
		}
		s.reset()
		return say("Okay, I cancelled that. Anything else?"), nil
	case nlu.Yes:
		if s.stage == idle {
			return say("Go ahead."), nil
		}
	}
	if s.stage != idle {
		return say("Sorry, I did not catch that." + s.reminder()), nil
	}
	return say("Sorry, I did not catch that. You can say: Abebe took 2 kilos of sugar for 240 birr."), nil
}

// advance asks for whatever is missing, then for confirmation.
func (s *Session) advance(ctx context.Context) (Reply, error) {
	p := &s.pending
	if p.Customer == "" {
		s.stage = needCustomer
		return say("Who is it for?"), nil
	}
	book, err := s.Store.Balances(ctx, s.Shop)
	if err != nil {
		return Reply{}, err
	}
	known, near := lookup(book, p.Customer)
	if known == nil && near != "" && !s.isNew {
		s.stage, s.similar = sameName, near
		return say("I have " + near + " in your book. Do you mean " + near + "?"), nil
	}
	if known != nil {
		p.Customer = known.Customer
	}
	if p.Kind == nlu.Payment && known == nil {
		who := p.Customer
		s.reset()
		return say(who + " is not in your book, so there is nothing to pay. Anything else?"), nil
	}
	if p.Amount <= 0 {
		s.stage = needAmount
		if p.Kind == nlu.Payment {
			return say("How much did " + p.Customer + " pay, in birr?"), nil
		}
		return say("How much is that in total, in birr?"), nil
	}
	s.stage = confirm
	if p.Kind == nlu.Payment {
		msg := p.Customer + " paid " + Birr(p.Amount) + "."
		if p.Amount > known.Amount {
			msg += " That is more than the " + Birr(max(known.Amount, 0)) + " they owe."
		}
		return say(msg + " Is that right?"), nil
	}
	return say(p.Customer + ", " + describe(*p) + Birr(p.Amount) + " on credit. Is that right?"), nil
}

func (s *Session) save(ctx context.Context) (Reply, error) {
	p := s.pending
	kind := ledger.Credit
	if p.Kind == nlu.Payment {
		kind = ledger.Payment
	}
	owed, err := s.Store.Save(ctx, s.Shop, ledger.Entry{
		Customer: p.Customer, Kind: kind, Amount: p.Amount,
		Item: p.Item, Quantity: p.Quantity, Unit: p.Unit, CallID: s.CallID, Turn: s.turn,
	})
	if err != nil {
		return Reply{}, err // stays in confirm, so another yes tries again
	}
	s.reset()
	return say("Saved. " + owes(p.Customer, owed) + " Anything else?"), nil
}

func (s *Session) balance(ctx context.Context, who string) (Reply, error) {
	if who == "" {
		return say("Whose balance do you want?" + s.reminder()), nil
	}
	book, err := s.Store.Balances(ctx, s.Shop)
	if err != nil {
		return Reply{}, err
	}
	known, near := lookup(book, who)
	switch {
	case known != nil:
		return say(owes(known.Customer, known.Amount) + s.reminder()), nil
	case near != "":
		for _, b := range book {
			if b.Customer == near {
				return say("I don't have " + who + ", but " + owes(near, b.Amount) + s.reminder()), nil
			}
		}
	}
	return say(who + " is not in your book." + s.reminder()), nil
}

func (s *Session) summary(ctx context.Context) (Reply, error) {
	book, err := s.Store.Balances(ctx, s.Shop)
	if err != nil {
		return Reply{}, err
	}
	var total int64
	var top []string
	n := 0
	for _, b := range book {
		if b.Amount <= 0 {
			continue
		}
		n++
		total += b.Amount
		if len(top) < 3 {
			top = append(top, b.Customer+" owes "+Birr(b.Amount))
		}
	}
	switch {
	case n == 0:
		return say("Nobody owes you anything." + s.reminder()), nil
	case n == 1:
		return say(top[0] + ". Nobody else owes you." + s.reminder()), nil
	}
	intro := "They are: "
	if n > 3 {
		intro = "The largest are: "
	}
	return say(fmt.Sprintf("%d people owe you %s in total. %s%s.%s",
		n, Birr(total), intro, strings.Join(top, ", "), s.reminder())), nil
}

func (s *Session) askUndo(ctx context.Context) (Reply, error) {
	if s.stage != idle {
		s.reset()
		return say("Okay, I cancelled that. Anything else?"), nil
	}
	e, err := s.Store.LastInCall(ctx, s.Shop, s.CallID)
	if errors.Is(err, ledger.ErrNotFound) {
		return say("You have not saved anything in this call. Anything else?"), nil
	}
	if err != nil {
		return Reply{}, err
	}
	s.stage, s.undoID = confirmUndo, e.ID
	what := "credit"
	if e.Kind == ledger.Payment {
		what = "payment"
	}
	return say("Remove " + e.Customer + "'s " + what + " of " + Birr(e.Amount) + "?"), nil
}

func (s *Session) undo(ctx context.Context) (Reply, error) {
	e, err := s.Store.LastInCall(ctx, s.Shop, s.CallID)
	if err != nil {
		return Reply{}, err
	}
	owed, err := s.Store.Void(ctx, s.Shop, s.undoID)
	if err != nil {
		return Reply{}, err
	}
	s.reset()
	return say("Removed. " + owes(e.Customer, owed) + " Anything else?"), nil
}

func (s *Session) bye() Reply {
	msg := "Goodbye!"
	if s.stage != idle {
		msg = "I did not save the last one. Goodbye!"
	}
	s.reset()
	return Reply{Text: msg, End: true}
}

func (s *Session) reset() {
	s.stage, s.pending, s.similar, s.isNew, s.undoID = idle, nlu.Intent{}, "", false, 0
}

// reminder repeats the open question after a side question.
func (s *Session) reminder() string {
	switch s.stage {
	case needCustomer:
		return " Who is the entry for?"
	case needAmount:
		return " For " + s.pending.Customer + ", how much is it in birr?"
	case sameName:
		return " Do you mean " + s.similar + "? Say yes or no."
	case confirm:
		return " Should I save " + Birr(s.pending.Amount) + " for " + s.pending.Customer + "? Say yes or no."
	case confirmUndo:
		return " Should I remove the last entry? Say yes or no."
	}
	return " Anything else?"
}

func say(t string) Reply { return Reply{Text: t} }

func owes(who string, amount int64) string {
	switch {
	case amount > 0:
		return who + " now owes " + Birr(amount) + "."
	case amount < 0:
		return "You owe " + who + " " + Birr(-amount) + "."
	}
	return who + " owes nothing."
}

func describe(p nlu.Intent) string {
	var w []string
	if p.Quantity > 0 {
		w = append(w, strconv.FormatFloat(p.Quantity, 'f', -1, 64))
		if p.Unit != "" {
			w = append(w, plural(p.Unit, p.Quantity))
			if p.Item != "" {
				w = append(w, "of")
			}
		}
	}
	if p.Item != "" {
		w = append(w, p.Item)
	}
	if len(w) == 0 {
		return ""
	}
	return strings.Join(w, " ") + ", "
}

// plural is needed because a model may answer "kilo" for "two kilos".
func plural(unit string, n float64) string {
	switch {
	case n <= 1 || unit == "kg" || strings.HasSuffix(unit, "s"):
		return unit
	case unit == "box":
		return "boxes"
	case unit == "loaf":
		return "loaves"
	}
	return unit + "s"
}

// Birr formats santim for speech.
func Birr(santim int64) string {
	if c := santim % 100; c != 0 {
		return fmt.Sprintf("%d.%02d birr", santim/100, c)
	}
	return fmt.Sprintf("%d birr", santim/100)
}

// lookup finds a customer by exact name, or else the one closest in spelling.
func lookup(book []ledger.Balance, who string) (known *ledger.Balance, near string) {
	key := ledger.Key(who)
	best := 3
	for i := range book {
		k := ledger.Key(book[i].Customer)
		if k == key {
			return &book[i], ""
		}
		limit := 1
		if len([]rune(key)) > 5 {
			limit = 2
		}
		if d := distance(k, key); d <= limit && d < best {
			best, near = d, book[i].Customer
		}
	}
	return nil, near
}

// distance is the Levenshtein edit distance.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := diag
			if x[i-1] != y[j-1] {
				cost++
			}
			diag = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(y)]
}
