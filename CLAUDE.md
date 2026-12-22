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

Not verified yet:
- A real Twilio call. Conversation Relay needs onboarding in the Console first
- Whether a Twilio trial works from Ethiopia (number verification, calling +251)
- A real language model. `internal/nlu/llm.go` was tested only against a fake server

## Next steps

1. Done: modules, tests, simulator.
2. Done: public repo at https://github.com/YonAndualem/dubeline
3. Twilio trial account (the user creates it), one real test call.
4. Choose a model provider and set LLM_BASE_URL, LLM_API_KEY, LLM_MODEL.
5. By 5 January: credit, payments and balances work on real calls.
6. By 15 January: Next.js dashboard, and tests with two or three shop owners.
7. By 22 January: deploy, record the demo, submit.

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
- Simulate a call: `go run ./cmd/simcall`
