package nlu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRules(t *testing.T) {
	cases := map[string]Intent{
		"Abebe took 2 kilos of sugar on credit.":                              {Kind: Credit, Customer: "Abebe", Quantity: 2, Unit: "kilos", Item: "sugar"},
		"Abebe took two kilos of sugar for 240 birr.":                         {Kind: Credit, Customer: "Abebe", Quantity: 2, Unit: "kilos", Item: "sugar", Amount: 24000},
		"Okay, Abebe Kebede bought 3 bottles of oil for 1,350 birr on credit": {Kind: Credit, Customer: "Abebe Kebede", Quantity: 3, Unit: "bottles", Item: "oil", Amount: 135000},
		"Sara took 2 kilos of sugar at 120 birr each":                         {Kind: Credit, Customer: "Sara", Quantity: 2, Unit: "kilos", Item: "sugar", Amount: 24000},
		"Sara took 3 kilos of teff at 95.50 birr per kilo":                    {Kind: Credit, Customer: "Sara", Quantity: 3, Unit: "kilos", Item: "teff", Amount: 28650},
		"Sara took half a kilo of coffee for two hundred and fifty birr":      {Kind: Credit, Customer: "Sara", Quantity: 0.5, Unit: "kilo", Item: "coffee", Amount: 25000},
		"Dawit took a kilo of sugar":                                          {Kind: Credit, Customer: "Dawit", Quantity: 1, Unit: "kilo", Item: "sugar"},
		"Dawit borrowed 500 birr":                                             {Kind: Credit, Customer: "Dawit", Amount: 50000},
		"Dawit took five eggs for sixty":                                      {Kind: Credit, Customer: "Dawit", Quantity: 5, Item: "eggs", Amount: 6000},
		"Dawit owes me 300 birr for bread":                                    {Kind: Credit, Customer: "Dawit", Amount: 30000, Item: "bread"},
		"Add 100 birr to Hana's account":                                      {Kind: Credit, Customer: "Hana", Amount: 10000},
		"Put 2 kilos of sugar on Hana's account for 240 birr":                 {Kind: Credit, Customer: "Hana", Quantity: 2, Unit: "kilos", Item: "sugar", Amount: 24000},
		"He took 2 kilos of sugar":                                            {Kind: Credit, Quantity: 2, Unit: "kilos", Item: "sugar"},
		"Abebe paid 100 birr":                                                 {Kind: Payment, Customer: "Abebe", Amount: 10000},
		"Abebe has paid me one thousand two hundred birr":                     {Kind: Payment, Customer: "Abebe", Amount: 120000},
		"Abebe gave me 50":                                                    {Kind: Payment, Customer: "Abebe", Amount: 5000},
		"I received 75 birr from Hana":                                        {Kind: Payment, Customer: "Hana", Amount: 7500},
		"How much does Abebe owe me?":                                         {Kind: Balance, Customer: "Abebe"},
		"What's Abebe Kebede's balance?":                                      {Kind: Balance, Customer: "Abebe Kebede"},
		"Who owes me the most?":                                               {Kind: Summary},
		"How much am I owed?":                                                 {Kind: Summary},
		"How much do they all owe me?":                                        {Kind: Summary},
		"Undo that":                                                           {Kind: Undo},
		"Yes.":                                                                {Kind: Yes},
		"Yes, that's right":                                                   {Kind: Yes},
		"No, that's wrong.":                                                   {Kind: No},
		"That's all, thank you":                                               {Kind: Bye},
		"The weather is nice":                                                 {Kind: Unknown},
		"":                                                                    {Kind: Unknown},
		"አበበ took 2 kilos of sugar for 240 birr":                              {Kind: Credit, Customer: "አበበ", Quantity: 2, Unit: "kilos", Item: "sugar", Amount: 24000},
	}
	for text, want := range cases {
		if got, _ := (Rules{}).Parse(context.Background(), text); got != want {
			t.Errorf("%q\n got %+v\nwant %+v", text, got, want)
		}
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"two hundred forty":             "240",
		"two hundred and forty-five":    "245",
		"twelve thousand three hundred": "12300",
		"a hundred":                     "100",
		"5 thousand":                    "5000",
		"two three":                     "2 3",
		"sugar and oil":                 "sugar and oil",
		"1,234,567 birr":                "1234567 birr",
		"It cost 99.50.":                "it cost 99.5",
		"five thousand and twenty":      "5020",
		"two kilos and three bottles":   "2 kilos and 3 bottles",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestBareAmount(t *testing.T) {
	for in, want := range map[string]int64{
		"240": 24000, "It's 240 birr": 24000, "two hundred": 20000, "sugar": 0, "20 or 30": 0, "2 kilos for 80 birr": 8000,
	} {
		if got := BareAmount(in); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
}

func model(t *testing.T, delay time.Duration, status int, content string) LLM {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		w.WriteHeader(status)
		w.Write([]byte(content))
	}))
	t.Cleanup(srv.Close)
	return LLM{BaseURL: srv.URL, Model: "test", Timeout: 100 * time.Millisecond}
}

func TestLLM(t *testing.T) {
	ctx := context.Background()
	good := `{"choices":[{"message":{"content":"{\"kind\":\"credit\",\"customer\":\"abebe\",\"item\":\"sugar\",\"quantity\":2,\"unit\":\"kilos\",\"amount_birr\":240}"}}]}`
	want := Intent{Kind: Credit, Customer: "Abebe", Item: "sugar", Quantity: 2, Unit: "kilos", Amount: 24000}
	if got, _ := model(t, 0, 200, good).Parse(ctx, "that guy Abebe grabbed sugar"); got != want {
		t.Errorf("got %+v", got)
	}
	// Every failure falls back to the rules.
	fallback := Intent{Kind: Payment, Customer: "Abebe", Amount: 10000}
	for name, m := range map[string]LLM{
		"slow":     model(t, 300*time.Millisecond, 200, good),
		"error":    model(t, 0, 500, "{}"),
		"garbage":  model(t, 0, 200, `{"choices":[{"message":{"content":"sure!"}}]}`),
		"empty":    model(t, 0, 200, `{"choices":[]}`),
		"bad kind": model(t, 0, 200, `{"choices":[{"message":{"content":"{\"kind\":\"wipe\"}"}}]}`),
	} {
		if got, err := m.Parse(ctx, "Abebe paid 100 birr"); err != nil || got != fallback {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestCorrection(t *testing.T) {
	for in, want := range map[string]int64{
		"no it was 350": 35000, "No, 250 birr": 25000, "actually make it three hundred": 30000, "350 not 300": 35000,
		"yes": 0, "no": 0, "no, Sara took bread for 50 birr": 0, "no, 3 kilos": 0, "no 2 kilos for 300": 0,
	} {
		if got := Correction(in); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
	if got := parse("that last one was a mistake take it out"); got.Kind != Undo {
		t.Errorf("got %+v", got)
	}
}
