package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 12, 20, 0, 0, 0, ist)

func TestBankFormats(t *testing.T) {
	for _, c := range []struct {
		msg, who string
		a        float64
	}{
		{"Dear UPI user A/C X1234 debited by 35.0 on date 11Dec26 trf to CHAI POINT Refno 634500000001 -SBI", "CHAI POINT", 35},
		{"Sent Rs.40.00\nFrom HDFC Bank A/C *1234\nTo CHAI POINT\nOn 12/12/26\nRef 634500000002\nSMS BLOCK UPI to 7308080808", "CHAI POINT", 40},
		{"ICICI Bank Acct XX123 debited for Rs 250.00 on 12-Dec-26; RAVI KUMAR credited. UPI:634500000003.", "RAVI KUMAR", 250},
		{"INR 100.00 debited\nA/c no. XX1234\n12-12-26, 10:15:00\nUPI/P2M/634500000004/CHAI POINT\nSMS BLOCKUPI to 919951860002", "CHAI POINT", 100},
		{"Sent Rs.120.00 from Kotak Bank AC X1234 to swiggy@ybl on 12-12-26.UPI Ref 634500000005.", "swiggy@ybl", 120},
		{"Rs 999.00 spent on your SBI Credit Card ending 1234 at AMAZON on 12/12/26.", "AMAZON", 999},
		{"Rs.50.00 debited from A/c XX1 on 12-12-26 to KIRANA. Avl Bal Rs.9,000.00", "KIRANA", 50},
	} {
		p, err := parseSMS(c.msg, testNow)
		if err != nil || p.W != c.who || p.A != c.a {
			t.Errorf("%q: got %q %v %v", c.msg, p.W, p.A, err)
		}
	}
	for _, m := range []string{
		"Your payment of Rs 500 is due. Paid bills get rewards.",
		"We have received your payment of Rs 500 paid towards card",
		"Rs 200 sent to you by RAVI",
		"Autopay: Rs 649 will be debited tomorrow",
		"",
	} {
		if _, err := parseSMS(m, testNow); err == nil {
			t.Error("should ignore:", m)
		}
	}
}

func TestHelplineNumberIsNotAPaymentID(t *testing.T) {
	a, _ := parseSMS("INR 10.00 debited from A/c XX1 to TEA on 12-12-26. SMS BLOCK to 919951860002", testNow)
	b, _ := parseSMS("INR 90.00 debited from A/c XX1 to BUS on 12-12-26. SMS BLOCK to 919951860002", testNow)
	if a.ID == b.ID {
		t.Fatal("two payments share an ID:", a.ID)
	}
}

func TestPhoneNumbers(t *testing.T) {
	for in, ok := range map[string]bool{
		"9876543210": true, "09876543210": true, "+91 98765-43210": true, "919876543210": true,
		"5876543210": false, "98765": false, "": false, "98765432100": false,
	} {
		p, got := normalPhone(in)
		if got != ok || ok && p != "+919876543210" {
			t.Errorf("%q: %q %v", in, p, got)
		}
	}
}

func TestInputValidation(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return testNow }
	a := signIn(t, h, code, "9876543210")
	now := testNow.UnixMilli()
	for name, body := range map[string]string{
		"negative": fmt.Sprintf(`{"a":-5,"w":"x","t":%d}`, now),
		"tiny":     fmt.Sprintf(`{"a":0.001,"w":"x","t":%d}`, now),
		"blank":    fmt.Sprintf(`{"a":5,"w":"   ","t":%d}`, now),
		"long":     fmt.Sprintf(`{"a":5,"w":"%s","t":%d}`, strings.Repeat("x", 200), now),
		"future":   `{"a":5,"w":"x","t":999999999999999999}`,
		"ancient":  `{"a":5,"w":"x","t":1}`,
		"not json": `hello`,
	} {
		if c := call(h, "POST", "/api/payments", body, a).Code; c != 400 {
			t.Errorf("%s: %d", name, c)
		}
	}
	for _, id := range []string{`{}`, `{"id":-1}`, `{"id":64}`, `{"id":"1"}`} {
		if c := call(h, "PUT", "/api/avatar", id, a).Code; c != 400 {
			t.Error("avatar", id, c)
		}
	}
	call(h, "PUT", "/api/avatar", `{"id":0}`, a)
	if me := call(h, "GET", "/api/me", "", a).Body.String(); !strings.Contains(me, `"avatar":0`) {
		t.Error(me)
	}
}

func TestEveryPrivateRouteNeedsSignIn(t *testing.T) {
	_, h, _ := setup(t)
	for _, r := range []string{"GET /api/me", "GET /api/payments?month=2026-12", "POST /api/payments", "DELETE /api/payments/1", "POST /api/sms", "POST /api/import", "POST /api/key", "PUT /api/avatar", "POST /api/logout", "DELETE /api/account"} {
		m, p, _ := strings.Cut(r, " ")
		for _, session := range []string{"", "forged"} {
			if c := call(h, m, p, "", session).Code; c != 401 {
				t.Error(r, session, c)
			}
		}
	}
	for _, p := range []string{"/server.go", "/orbit.db", "/.env", "/web/app.js"} {
		if c := call(h, "GET", p, "", "").Code; c != 404 {
			t.Error(p, c)
		}
	}
}

func TestLogoutOriginAndExpiry(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return testNow }
	a := signIn(t, h, code, "9876543210")

	r := httptest.NewRequest("DELETE", "/api/account", nil)
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: cookie, Value: a})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-site write:", w.Code)
	}

	s.now = func() time.Time { return testNow.Add(sessionTTL + time.Hour) }
	if c := call(h, "GET", "/api/me", "", a).Code; c != 401 {
		t.Fatal("expired session:", c)
	}
	s.now = func() time.Time { return testNow }
	call(h, "POST", "/api/logout", "", a)
	if c := call(h, "GET", "/api/me", "", a).Code; c != 401 {
		t.Fatal("after logout:", c)
	}
}

func TestCodeExpiresAndWorksOnce(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return testNow }
	call(h, "POST", "/api/auth/code", `{"phone":"9876543210"}`, "")
	verify := func() int {
		return call(h, "POST", "/api/auth/verify", `{"phone":"9876543210","code":"`+*code+`"}`, "").Code
	}
	s.now = func() time.Time { return testNow.Add(6 * time.Minute) }
	if verify() != 401 {
		t.Fatal("expired code accepted")
	}
	s.now = func() time.Time { return testNow }
	if verify() != 200 || verify() != 401 {
		t.Fatal("code must work exactly once")
	}
}

func TestDataSurvivesRestartAndOldDatabaseUpgrades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.Query(`CREATE TABLE users(id INTEGER PRIMARY KEY, phone TEXT UNIQUE NOT NULL, created INTEGER NOT NULL, ingest_hash TEXT UNIQUE, last_ingest INTEGER NOT NULL DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.Query(`INSERT INTO users(phone, created) VALUES('+919876543210', 1)`); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		db, err := openDB(path)
		if err != nil {
			t.Fatal(err)
		}

		if err := db.migrate(); err != nil {
			db.Close()
			t.Fatal(err)
		}

		rows, _, err := db.Query(`SELECT phone, avatar FROM users`)
		if err != nil || len(rows) != 1 || rows[0][1].(int64) != -1 {
			db.Close()
			t.Fatal(rows, err)
		}

		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManyPhonesAtOnce(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return testNow }
	a := signIn(t, h, code, "9876543210")
	key := strings.Split(call(h, "POST", "/api/key", "", a).Body.String(), `"`)[3]
	var wg sync.WaitGroup
	for i := range 150 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			msg := fmt.Sprintf("Rs 10 debited to TEA UPI Ref %012d", i%100)
			if c := call(h, "POST", "/ingest/"+key, msg, "").Code; c != 200 {
				t.Error(c)
			}
		}()
	}
	wg.Wait()
	got := call(h, "GET", "/api/payments?month=2026-12", "", a).Body.String()
	if n := strings.Count(got, `"w":"TEA"`); n != 100 {
		t.Fatal("want 100 unique payments, got", n)
	}
}

func TestStatementMatchesSMSAndBadFiles(t *testing.T) {
	s, h, code := setup(t)
	s.now = func() time.Time { return testNow }
	a := signIn(t, h, code, "9876543210")
	call(h, "POST", "/api/sms", `{"text":"Rs 20 debited on 03-11-26 to Chai UPI Ref 634500000009"}`, a)
	w := call(h, "POST", "/api/import", "Date,Narration,Debit\n03/11/2026,UPI/DR/634500000009/Chai/YESB,20\n", a)
	if !strings.Contains(w.Body.String(), `"added":0`) {
		t.Error("same payment counted twice:", w.Body)
	}
	for _, bad := range []string{"", "not,a,statement\n1,2,3\n", "\x00\x01\x02", "PK\x03\x04excel"} {
		if c := call(h, "POST", "/api/import", bad, a).Code; c != 400 {
			t.Errorf("%q: %d", bad, c)
		}
	}
}

func TestSMSProvider(t *testing.T) {
	var body, auth string
	status := 200
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body, auth = string(b), r.Header.Get("authkey")
		if status == 200 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"type":"success","message":"OTP sent"}`))
		} else {
			w.WriteHeader(status)
		}
	}))
	defer p.Close()
	send := httpSender(p.URL, "authkey: k1", `{"mobile":"{phone}","otp":"{code}"}`)
	if err := send(context.Background(), "+919876543210", "123456"); err != nil {
		t.Fatal(err)
	}
	if body != `{"mobile":"919876543210","otp":"123456"}` || auth != "k1" {
		t.Fatal(body, auth)
	}
	status = 500
	if send(context.Background(), "+919876543210", "1") == nil {
		t.Fatal("provider error ignored")
	}
}
