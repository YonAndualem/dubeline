// Package nlu turns a spoken sentence into an Intent.
package nlu

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type Kind string

const (
	Unknown Kind = "unknown"
	Credit  Kind = "credit"
	Payment Kind = "payment"
	Balance Kind = "balance"
	Summary Kind = "summary"
	Undo    Kind = "undo"
	Help    Kind = "help"
	Bye     Kind = "bye"
	Yes     Kind = "yes"
	No      Kind = "no"
)

// Intent is what the caller wants. Amount is in santim; zero means not said.
type Intent struct {
	Kind     Kind
	Customer string
	Item     string
	Quantity float64
	Unit     string
	Amount   int64
}

type Parser interface {
	Parse(ctx context.Context, text string) (Intent, error)
}

// Rules is a fast offline parser for the common ways of saying things.
type Rules struct{}

func (Rules) Parse(_ context.Context, text string) (Intent, error) { return parse(text), nil }

const (
	name  = `(\p{L}[\p{L}'-]*(?: \p{L}[\p{L}'-]*){0,2}?)`
	num   = `(\d+(?:\.\d+)?)`
	units = `(kilograms?|kilos?|kg|grams?|liters?|litres?|bottles?|packets?|packs?|pieces?|bags?|boxes|box|loaves|loaf|cans?|dozens?|cartons?|bars?|cups?|quintals?)`
)

var (
	fillers  = regexp.MustCompile(`^(?:(?:okay|ok|so|um|uh|hi|hello|hey|please|and|also|then|today|yesterday|now|well|my customer|customer|write|record|write down|record that|no|yes|yeah) )+`)
	trailing = regexp.MustCompile(` ?\b(?:on credit|on dube|on account|on loan|as credit|as dube|today|yesterday|please|just now|dube)\b`)

	reYes  = regexp.MustCompile(`^(?:yes|yeah|yep|yup|correct|right|that's right|that is right|that's correct|that is correct|sure|ok|okay|save it|awo|ishi|eshi)(?: (?:yes|please|correct|right|save it|that's right|that's correct|that is right|that is correct|thank you|thanks))*$`)
	reNo   = regexp.MustCompile(`^(?:no|nope|nah|wrong|that's wrong|that is wrong|not right|cancel|cancel that|aydelem)(?: (?:no|wrong|cancel|that's wrong|that is wrong|cancel that|thanks|thank you))*$`)
	reBye  = regexp.MustCompile(`\b(?:goodbye|good bye|bye|that's all|that is all|that's it|nothing else|i'm done|i am done|hang up)\b`)
	reUndo = regexp.MustCompile(`\b(?:undo|delete (?:that|the last|it)|remove (?:that|the last|it)|take (?:that|it) (?:back|out))\b|\bwas a mistake\b`)
	reHelp = regexp.MustCompile(`^help\b|\bwhat can (?:you|i)\b|\bhow does this work\b`)
	reSum  = regexp.MustCompile(`\bwho owes\b|\bhow much am i owed\b|\bhow much (?:do|does) (?:everyone|everybody|people|they|all)\b.*\bowe\b|\b(?:total|summary)\b`)

	reBal = []*regexp.Regexp{
		regexp.MustCompile(`\bhow much (?:does|do|did|is) ` + name + ` (?:still )?owe`),
		regexp.MustCompile(`\bwhat (?:does|do) ` + name + ` (?:still )?owe`),
		regexp.MustCompile(`\b(?:what is|what's|check|tell me) ` + name + `'s (?:balance|debt|account)`),
		regexp.MustCompile(`\b(?:balance|debt|account) (?:for|of) ` + name + `$`),
	}
	rePay = []*regexp.Regexp{
		regexp.MustCompile(`^` + name + ` (?:has |have |just )*(?:paid|pays|repaid|returned|gave|settled)\b(.*)$`),
		regexp.MustCompile(`^(?:payment|i (?:got|received)) (?:of )?(.*?) ?\bfrom ` + name + `$`),
	}
	reCredit = regexp.MustCompile(`^` + name + ` (?:has |have |just )*(?:took|takes|taken|take|bought|buys|got|borrowed|owes)\b(?: me)?(.*)$`)
	reAdd    = regexp.MustCompile(`^(?:add|put|give|gave) (.*?) (?:to|on|for) ` + name + `(?:'s)?(?: (?:account|tab|book|name))?( for .*)?$`)

	reMoney = regexp.MustCompile(`(?:\b(?:for|worth|at|costs?|costing|price is|total) )?` + num + ` ?(?:birr|birrs|etb|br)\b( (?:each|per \p{L}+|a (?:kilo|liter|litre|piece|bottle|packet|bag|box|loaf)|for each))?`)
	reFor   = regexp.MustCompile(`\bfor ` + num + `$`)
	reQty   = regexp.MustCompile(`^(?:` + num + ` )(?:` + units + ` )?(?:of )?(.*)$`)
	reNum   = regexp.MustCompile(num)
	reFix   = regexp.MustCompile(`^(?:(?:no|nope|wrong|sorry|wait|actually|not right|i said|i mean|i meant|it's|it is|it was|make it|make that|that's|it should be|should be|the price is|the price was|the total is|the total was|total|only|just) )*` +
		num + `(?: ?(?:birr|birrs|etb|br))?(?: not ` + num + `(?: ?(?:birr|birrs|etb|br))?)?$`)
)

func parse(text string) Intent {
	s := Normalize(text)
	if s == "" {
		return Intent{Kind: Unknown}
	}
	switch {
	case reYes.MatchString(s):
		return Intent{Kind: Yes}
	case reNo.MatchString(s):
		return Intent{Kind: No}
	}
	for _, re := range reBal {
		if m := re.FindStringSubmatch(s); m != nil && !pronoun(strings.Fields(m[1])[0]) {
			return Intent{Kind: Balance, Customer: Title(m[1])}
		}
	}
	switch {
	case reSum.MatchString(s):
		return Intent{Kind: Summary}
	case reUndo.MatchString(s):
		return Intent{Kind: Undo}
	case reHelp.MatchString(s):
		return Intent{Kind: Help}
	}

	s = strings.TrimSpace(trailing.ReplaceAllString(fillers.ReplaceAllString(s, ""), ""))
	// "I gave Almaz coffee" is not a payment to the shop.
	if m := rePay[0].FindStringSubmatch(s); m != nil && !shopkeeper(m[1]) {
		return Intent{Kind: Payment, Customer: person(m[1]), Amount: anyMoney(m[2])}
	}
	if m := rePay[1].FindStringSubmatch(s); m != nil {
		return Intent{Kind: Payment, Customer: person(m[2]), Amount: anyMoney(m[1])}
	}
	if m := reAdd.FindStringSubmatch(s); m != nil {
		return goods(person(m[2]), m[1]+m[3])
	}
	if m := reCredit.FindStringSubmatch(s); m != nil {
		return goods(person(m[1]), m[2])
	}
	if reBye.MatchString(s) {
		return Intent{Kind: Bye}
	}
	return Intent{Kind: Unknown}
}

// goods reads "2 kilos of sugar for 240 birr".
func goods(customer, rest string) Intent {
	in := Intent{Kind: Credit, Customer: customer}
	rest = strings.TrimSpace(rest)
	each := false
	if m := reMoney.FindStringSubmatch(rest); m != nil {
		in.Amount = Santim(m[1])
		each = m[2] != ""
		rest = strings.Replace(rest, m[0], " ", 1)
	} else if m := reFor.FindStringSubmatch(rest); m != nil {
		in.Amount = Santim(m[1])
		rest = strings.TrimSuffix(rest, m[0])
	}
	rest = strings.Join(strings.Fields(rest), " ")
	if m := reQty.FindStringSubmatch(rest); m != nil {
		in.Quantity, _ = strconv.ParseFloat(m[1], 64)
		in.Unit, rest = m[2], m[3]
	}
	for _, p := range []string{"for ", "of ", "some ", "a ", "an ", "the "} {
		rest = strings.TrimPrefix(rest, p)
	}
	in.Item = strings.TrimSpace(rest)
	if each && in.Quantity > 0 {
		in.Amount = int64(math.Round(float64(in.Amount) * in.Quantity))
	}
	return in
}

func anyMoney(s string) int64 {
	if m := reMoney.FindStringSubmatch(s); m != nil {
		return Santim(m[1])
	}
	return BareAmount(s)
}

// BareAmount reads the amount from an answer such as "240" or "it's 240 birr".
// Two different numbers are ambiguous, so it returns 0 and the caller is asked again.
func BareAmount(text string) int64 {
	s := Normalize(text)
	if m := reMoney.FindStringSubmatch(s); m != nil {
		return Santim(m[1])
	}
	all := reNum.FindAllString(s, -1)
	if len(all) != 1 {
		return 0
	}
	return Santim(all[0])
}

// Correction reads a new amount from "no, it was 350" or "350, not 300". Anything
// longer gives 0, because it may be about more than the amount.
func Correction(text string) int64 {
	if m := reFix.FindStringSubmatch(Normalize(text)); m != nil {
		return Santim(m[1])
	}
	return 0
}

// BareName reads a name from an answer such as "it's Abebe".
func BareName(text string) string {
	s := fillers.ReplaceAllString(Normalize(text), "")
	for _, p := range []string{"it's for ", "it is for ", "it's ", "it is ", "his name is ", "her name is ", "the name is ", "for "} {
		s = strings.TrimPrefix(s, p)
	}
	w := strings.Fields(s)
	if len(w) == 0 || len(w) > 3 || reNum.MatchString(s) {
		return ""
	}
	return person(s)
}

// Santim converts "240.50" to 24050. Out-of-range input gives 0.
func Santim(s string) int64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 || f > 10_000_000 {
		return 0
	}
	return int64(math.Round(f * 100))
}

func pronoun(s string) bool {
	switch s {
	case "i", "he", "she", "they", "it", "we", "you", "who", "someone", "somebody", "everyone", "everybody":
		return true
	}
	return false
}

func shopkeeper(s string) bool {
	first, _, _ := strings.Cut(s, " ")
	return first == "i" || first == "we"
}

func person(s string) string {
	s = strings.TrimSpace(strings.TrimSuffix(s, "'s"))
	if pronoun(s) {
		return ""
	}
	return Title(s)
}

func Title(s string) string {
	w := strings.Fields(s)
	for i := range w {
		r := []rune(w[i])
		r[0] = unicode.ToUpper(r[0])
		w[i] = string(r)
	}
	return strings.Join(w, " ")
}
