package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	cookie     = "orbit_session"
	sessionTTL = 180 * 24 * time.Hour
)

var mobile = regexp.MustCompile(`^[6-9]\d{9}$`)

// normalPhone accepts Indian mobile numbers with or without +91.
func normalPhone(s string) (string, bool) {
	s = strings.NewReplacer(" ", "", "-", "").Replace(s)
	s = strings.TrimPrefix(s, "+91")
	if len(s) == 11 {
		s = strings.TrimPrefix(s, "0")
	}
	if len(s) == 12 {
		s = strings.TrimPrefix(s, "91")
	}
	return "+91" + s, mobile.MatchString(s)
}

func (s *Server) hash(v string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(v))
	return hex.EncodeToString(m.Sum(nil))
}

// Sender delivers a one-time code.
type Sender func(ctx context.Context, phone, code string) error

func consoleSender(_ context.Context, phone, code string) error {
	log.Printf("DEV MODE: code for %s is %s", phone, code)
	return nil
}

// httpSender works with any SMS provider that takes a JSON POST. In body,
// {phone} becomes the number without "+" and {code} the one-time code.
func httpSender(url, header, body string) Sender {
	return func(ctx context.Context, phone, code string) error {
		b := strings.NewReplacer("{phone}", strings.TrimPrefix(phone, "+"), "{code}", code).Replace(body)
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBufferString(b))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if k, v, ok := strings.Cut(header, ":"); ok {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()

		if res.StatusCode/100 != 2 {
			return fmt.Errorf("sms provider returned %s", res.Status)
		}

		var result struct {
			Type string `json:"type"`
		}

		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil {
			return fmt.Errorf("could not read SMS provider response: %w", err)
		}

		if result.Type != "success" {
			return fmt.Errorf("SMS provider did not confirm success (type: %q)", result.Type)
		}

		return nil
	}
}

// limiter caps requests per key per hour, to stop SMS bill abuse.
type limiter struct {
	mu    sync.Mutex
	max   int
	start time.Time
	n     map[string]int
}

func (l *limiter) ok(k string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.start) > time.Hour {
		l.start, l.n = time.Now(), map[string]int{}
	}
	l.n[k]++
	return l.n[k] <= l.max
}

func (s *Server) clientIP(r *http.Request) string {
	if s.trustProxy {
		// The last entry is the one added by our own proxy.
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (s *Server) requestCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Phone string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "Enter your mobile number.")
		return
	}
	phone, ok := normalPhone(in.Phone)
	if !ok {
		fail(w, 400, "Enter a 10 digit mobile number.")
		return
	}
	if !s.ipLimit.ok(s.clientIP(r)) || !s.allLimit.ok("all") {
		fail(w, 429, "Too many codes requested. Try again later.")
		return
	}
	now := s.now().Unix()
	var sent, start, count int64
	rows, _, err := s.db.Query(`SELECT sent, window_start, count FROM otps WHERE phone=?`, phone)
	if err != nil {
		oops(w, err)
		return
	}
	if len(rows) > 0 {
		sent, start, count = rows[0][0].(int64), rows[0][1].(int64), rows[0][2].(int64)
	}
	if now-start >= 3600 {
		start, count = now, 0
	}
	if now-sent < 30 || count >= 5 {
		fail(w, 429, "Please wait before asking for another code.")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		oops(w, err)
		return
	}
	code := fmt.Sprintf("%06d", n.Int64())
	if _, _, err := s.db.Query(`INSERT INTO otps(phone, hash, expires, tries, sent, window_start, count) VALUES(?,?,?,0,?,?,?)
		ON CONFLICT(phone) DO UPDATE SET hash=EXCLUDED.hash, expires=EXCLUDED.expires, tries=0, sent=EXCLUDED.sent, window_start=EXCLUDED.window_start, count=EXCLUDED.count`,
		phone, s.hash(phone+code), now+300, now, start, count+1); err != nil {
		oops(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.send(ctx, phone, code); err != nil {
		log.Print(err)
		fail(w, 502, "Could not send the SMS. Try again.")
		return
	}
	reply(w, map[string]bool{"sent": true})
}

func (s *Server) verifyCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Phone, Code string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "Enter the code.")
		return
	}
	phone, _ := normalPhone(in.Phone)
	now := s.now().Unix()
	// Count the try first, so parallel guesses cannot get past the limit.
	rows, _, err := s.db.Query(`UPDATE otps SET tries=tries+1 WHERE phone=? AND tries<5 AND expires>? RETURNING hash`, phone, now)
	if err != nil {
		oops(w, err)
		return
	}
	if len(rows) == 0 || !hmac.Equal([]byte(rows[0][0].(string)), []byte(s.hash(phone+in.Code))) {
		fail(w, 401, "Wrong or expired code.")
		return
	}
	token := rand.Text()
	err = errors.Join(
		s.exec(`UPDATE otps SET expires=0 WHERE phone=?`, phone),
		s.exec(`INSERT INTO users(phone, created) VALUES(?,?) ON CONFLICT(phone) DO NOTHING`, phone, now),
		s.exec(`INSERT INTO sessions SELECT ?, id, ? FROM users WHERE phone=?`, s.hash(token), now+int64(sessionTTL.Seconds()), phone),
		s.exec(`DELETE FROM sessions WHERE expires<?`, now),
	)
	if err != nil {
		oops(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode})
	reply(w, map[string]bool{"ok": true})
}
