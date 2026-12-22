# Dube Line

A phone line that keeps a small shop's credit book (*dube*). The owner calls from
any phone, says "Abebe took 2 kilos of sugar for 240 birr", confirms, and hears
the new balance. Built for the Twilio Voice AI Hackathon.

## Try it without Twilio

```
go mod tidy
DEV_MODE=true go run ./cmd/server
```

On Windows PowerShell, use `$env:DEV_MODE="true"; go run ./cmd/server` instead.

In a second terminal, "call" it by typing:

```
go run ./cmd/simcall
```

This keeps entries in memory only. To keep them, run `docker compose up -d` and
set `DATABASE_URL` as in `.env.example`. Tables are created on first start.

## Connect a real phone number

1. In the Twilio Console, complete the Conversation Relay onboarding, which
   includes accepting the AI features addendum, and get a number with voice.
2. Make the server reachable over HTTPS, for example with `ngrok http 8080`.
3. Copy `.env.example` to `.env` and fill it in. The server reads real environment
   variables, so load the file first: `set -a; . ./.env; set +a` (Git Bash on Windows).
4. Run `go run ./cmd/server` without `DEV_MODE`.
5. Set the number's "A call comes in" webhook to `PUBLIC_URL/voice`, method POST.

## See the book in a browser

The dashboard in `dashboard/` is a Next.js page that shows who owes what. New
entries appear while a call is going on. It only reads the book.

1. Set `API_TOKEN` for the Go server to a long random value and start it.
2. In `dashboard/`, copy `.env.example` to `.env.local` and fill it in.
3. Run `npm install`, then `npm run dev`, and open http://localhost:3000.

## How it works

```
caller <-> Twilio Conversation Relay (speech <-> text) <-> /relay WebSocket
             -> nlu     finds who, what and how much
             -> dialog  asks for anything missing, then for a yes
             -> ledger  PostgreSQL <- /api/book <- dashboard (Next.js)
```

- Nothing is saved until the caller says yes or presses 1. Pressing 2 means no.
- The language model only extracts fields. Balances always come from the database.
- Any model with an OpenAI-style API works. We use Gemini 3.1 Flash-Lite.
- If the model is slow, a second request is sent and the first good answer wins.
- Without a model, or when it fails, built-in rules handle common sentences.
- Undo keeps the row and marks it, so the history stays complete.

## Known limits

- English only for now. Amharic depends on what Twilio's speech providers support.
- A shop is identified by caller number, which can be faked. Add a PIN before
  real shops use this.

## Tests

`go test ./...` runs everything except the PostgreSQL test. For that one, set
`TEST_DATABASE_URL` to an empty database.
