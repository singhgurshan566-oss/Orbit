package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) (*Server, http.Handler, *string) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	db, err := openDB(databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	if err := db.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Query(`TRUNCATE TABLE payments, sessions, otps, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}

	code := new(string)
	s := newServer(db, []byte("test"), func(_ context.Context, _, c string) error {
		*code = c
		return nil
	})

	return s, s.handler(), code
}

func call(h http.Handler, method, path, body, session string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if session != "" {
		r.AddCookie(&http.Cookie{Name: cookie, Value: session})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func signIn(t *testing.T, h http.Handler, code *string, phone string) string {
	if w := call(h, "POST", "/api/auth/code", `{"phone":"`+phone+`"}`, ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	w := call(h, "POST", "/api/auth/verify", `{"phone":"`+phone+`","code":"`+*code+`"}`, "")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	return w.Result().Cookies()[0].Value
}

func TestSignInIngestAndIsolation(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return time.Date(2026, 12, 12, 20, 0, 0, 0, ist) }
	a := signIn(t, h, code, "9876543210")
	b := signIn(t, h, code, "9123456780")
	var k struct{ Key string }
	json.Unmarshal(call(h, "POST", "/api/key", "", a).Body.Bytes(), &k)
	sms := `{"text":"Rs.249.50 debited from A/c XX1234 on 12-12-26 to SWIGGY. UPI Ref 634512345678"}`
	call(h, "POST", "/ingest/"+k.Key, sms, "")
	call(h, "POST", "/ingest/"+k.Key, sms, "") // forwarder retry
	got := call(h, "GET", "/api/payments?month=2026-12", "", a).Body.String()
	if strings.Count(got, `"w":"SWIGGY"`) != 1 || !strings.Contains(got, `"a":249.5`) {
		t.Fatal(got)
	}
	if other := call(h, "GET", "/api/payments?month=2026-12", "", b).Body.String(); strings.TrimSpace(other) != "[]" {
		t.Fatal("leak: " + other)
	}
	call(h, "DELETE", "/api/payments/1", "", b)
	if !strings.Contains(call(h, "GET", "/api/payments?month=2026-12", "", a).Body.String(), "SWIGGY") {
		t.Fatal("another user deleted it")
	}
	if c := call(h, "POST", "/ingest/wrong", sms, "").Code; c != 401 {
		t.Fatal(c)
	}
	call(h, "DELETE", "/api/account", "", a)
	if c := call(h, "GET", "/api/me", "", a).Code; c != 401 {
		t.Fatal(c)
	}
}

func TestCodeGuessingIsLimited(t *testing.T) {
	_, h, code := setup(t)
	call(h, "POST", "/api/auth/code", `{"phone":"9876543210"}`, "")
	wrong := "000000"
	if *code == wrong {
		wrong = "111111"
	}
	for range 5 {
		call(h, "POST", "/api/auth/verify", `{"phone":"9876543210","code":"`+wrong+`"}`, "")
	}
	if c := call(h, "POST", "/api/auth/verify", `{"phone":"9876543210","code":"`+*code+`"}`, "").Code; c != 401 {
		t.Fatal(c)
	}
	if c := call(h, "POST", "/api/auth/code", `{"phone":"9876543210"}`, "").Code; c != 429 {
		t.Fatal(c)
	}
}

func TestSMSParsing(t *testing.T) {
	now := time.Date(2026, 12, 12, 20, 0, 0, 0, ist)
	p, err := parseSMS("Dear UPI user A/C X1234 debited by 35.0 on date 11Dec26 trf to CHAI POINT Refno 634500000001", now)
	if err != nil || p.A != 35 || p.W != "CHAI POINT" {
		t.Fatal(p, err)
	}
	p, err = parseSMS("Rs 500.00 debited from a/c **99 on 10-12-26; RAVI KUMAR credited. UPI:634500000002", now)
	if err != nil || p.W != "RAVI KUMAR" {
		t.Fatal(p, err)
	}
	for _, m := range []string{
		"123456 is your OTP to pay Rs 500",
		"Rs 900 credited to your account",
		"Payment of Rs 40 to X failed. Amount debited will be refunded",
		"RAVI has requested Rs 200. Pay to approve",
	} {
		if _, err := parseSMS(m, now); err == nil {
			t.Error("should ignore:", m)
		}
	}
}
