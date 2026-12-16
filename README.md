# Orbit

Track UPI spending. Users sign in with a mobile number, their phone forwards
bank debit SMS to a private link, and each payment appears as a glowing dot.

## Try it on your computer

Needs Go 1.24, a C compiler and the SQLite headers
(Ubuntu: `sudo apt install build-essential libsqlite3-dev`; macOS: Xcode
command line tools).

    ORBIT_DEV=1 go run .

Open http://127.0.0.1:8080. The sign-in code is printed in the terminal.
Dev mode only accepts connections from your own machine.

    go test ./...

## Deploy

You need a Linux server with Docker, and a domain pointing to it.

1. Copy this folder to the server and run `cp .env.example .env`.
2. Fill in `.env`.
3. `docker compose up -d --build`

On a hosting platform instead, use the `Dockerfile`, **attach a persistent disk
at `/data`** (without it, every redeploy erases all users), set the variables
from `.env.example`, and set `TRUST_PROXY=1`. Run one instance only.

## SMS codes

Sending OTPs in India needs an account with an SMS provider and DLT
registration of your sender ID and message template. Set `SMS_URL`,
`SMS_AUTH_HEADER` and `SMS_BODY` to match your provider's documentation. The
sample body is a placeholder, so check the field names and send yourself a test.

## Before inviting people

- [ ] Sign in on the live site with a real phone.
- [ ] Link an Android phone and an iPhone, make a small payment, check it appears.
- [ ] Paste real messages from a few banks. Formats differ; add failing ones
      (with numbers changed) to `server_test.go` and adjust `sms.go`.
- [ ] Back up daily: `sqlite3 orbit.db ".backup backup.db"`, and store it elsewhere.
- [ ] Publish a privacy policy. You are holding people's phone numbers and
      spending, so India's data protection law (DPDP) is relevant.

## Limits

- No UPI app gives third parties a feed of a user's payments. Orbit only sees
  what arrives by SMS, statement upload or manual entry.
- Some banks send no SMS for small UPI payments, so totals can be short.
- A statement upload matches SMS entries by the 12 digit UPI reference. Entries
  without one may appear twice.
- The faces in `web/faces.png` were cut from a picture you supplied. Before a
  public launch, make sure its licence allows use in your app, or replace it
  (64 faces in an 8 x 8 grid).
