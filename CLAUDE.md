# Dube Line

Voice agent that keeps a small Ethiopian shop's credit book (*dube*) over the phone.
Solo entry for the Twilio Voice AI Hackathon (https://twilio.devpost.com/), Track 1
(phone agents and hotlines). README.md covers setup and architecture.

## Deadline

26 January 2027, 4:00 AM Addis Ababa time (25 January, 5:00 PM Pacific). Aim to submit by 22 January.

Required for submission:
- Working voice agent using Twilio Conversation Relay, with an AI backend
- Phone number judges can call, or a link that triggers a call to them
- Public repo with an open source license visible (MIT is in place)
- Text description, and a public YouTube demo under 3 minutes

Judged equally on: technical implementation, design, potential impact, idea, presentation.

## Status on 22 December 2026

Done: Go backend, PostgreSQL store, dialog flow, call simulator, tests.
Verified on the user's Windows machine (Go 1.27, Docker): `go mod tidy` (go.sum exists), all tests
including PostgreSQL 16, Docker build, docker compose, and simulated calls with signed webhooks
and entries kept across a server restart.

The dashboard (`dashboard/`, Next.js) shows balances and entries for the one shop in SHOP_PHONE,
behind a password. It reads `/api/book` on the server side. Checked in Chrome with simulated calls.

Language model: Gemini `gemini-3.1-flash-lite`, reasoning effort `minimal`, through its OpenAI-style
API. It understood all 18 messy test sentences when it answered (the rules alone: 8). The free tier refuses
more than about 15 requests a minute and sometimes stalls, so a second request goes out after 1.2 s.

Not verified yet:
- A real Twilio call. Conversation Relay needs onboarding in the Console first
- Calls between a +251 phone and the Twilio number
- Model speed at call time: the free Gemini key took 0.5 to 4 seconds an answer on 22 December

## Next steps

1. Done: modules, tests, simulator.
2. Done: public repo at https://github.com/YonAndualem/dubeline
3. Trial account exists, but trials block Conversation Relay. Upgrade it with the hackathon's
   $25 promo code (request form on the Devpost Resources page, by 22 January 12:00 PT; none are
   sent 23 December to 4 January; not guaranteed). Then one real test call. Requested on
   22 December. Do not upgrade before the code arrives; if none by 8 January, pay instead.
4. Done: Gemini. Before shop owners or judges call, move the key to the paid tier: the free one
   is limited, and Google may use what is sent to it to improve its products.
5. By 5 January: credit, payments and balances work on real calls.
6. By 15 January: tests with two or three shop owners, and a page for calling from the browser
   (Twilio Voice SDK; judges can use it too). The dashboard itself is done.
7. By 22 January: deploy, record the demo, submit.
8. Keep the number and server working until judging ends (16 February). The promo code
   expires 25 January, so this needs a small paid Twilio balance.

## Rules to keep

- Save nothing until the caller confirms.
- The model only extracts fields. Balances come from the ledger.
- Money is int64 santim, never a float.
- Entries are voided, never deleted.
- Keep the webhook signature check. Never commit `.env` or print keys.
- Caller number identifies the shop and can be faked: add a PIN before real use.

## Commands

- Test: `go test ./...` (set TEST_DATABASE_URL to an empty database for the PostgreSQL test)
- Run: `DEV_MODE=true go run ./cmd/server` (PowerShell: `$env:DEV_MODE="true"; go run ./cmd/server`)
- Test the real model: load `.env`, then `LLM_LIVE_TEST=1 go test -count=1 -run LiveModel -v ./internal/nlu`
- Simulate a call: `go run ./cmd/simcall`
- Dashboard: in `dashboard/`, `npm run dev` (needs API_TOKEN on the server and `.env.local`)
