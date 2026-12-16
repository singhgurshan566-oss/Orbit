package main

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var web embed.FS

const maxBody = 5 << 20

type Server struct {
	db                 *DB
	secret             []byte
	send               Sender
	secure, trustProxy bool
	now                func() time.Time
	ipLimit, allLimit  *limiter
	ingestLimit        *limiter
}

func newServer(db *DB, secret []byte, send Sender) *Server {
	return &Server{db: db, secret: secret, send: send, secure: true, now: time.Now,
		ipLimit: &limiter{max: 20}, allLimit: &limiter{max: 500}, ingestLimit: &limiter{max: 200}}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func oops(w http.ResponseWriter, err error) {
	log.Print(err)
	fail(w, 500, "Something went wrong. Try again.")
}

func (s *Server) exec(q string, args ...any) error {
	_, _, err := s.db.Query(q, args...)
	return err
}

func (s *Server) add(user int64, p Payment) (bool, error) {
	noTime := 0
	if p.NoTime {
		noTime = 1
	}
	_, n, err := s.db.Query(`INSERT INTO payments(user_id,ext,t,paise,who,cat,source,no_time) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(user_id, ext) DO NOTHING`,
		user, p.ID, p.T, int64(math.Round(p.A*100)), p.W, p.C, p.Source, noTime)
	return n > 0, err
}

type authed func(w http.ResponseWriter, r *http.Request, user int64)

// signedIn checks the session cookie.
func (s *Server) signedIn(h authed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookie)
		if err != nil {
			fail(w, 401, "Please sign in.")
			return
		}
		rows, _, err := s.db.Query(`SELECT user_id FROM sessions WHERE hash=? AND expires>?`, s.hash(c.Value), s.now().Unix())
		if err != nil {
			oops(w, err)
			return
		}
		if len(rows) == 0 {
			fail(w, 401, "Please sign in.")
			return
		}
		h(w, r, rows[0][0].(int64))
	}
}

// ingest receives SMS text from the user's phone. It is authorised by the
// user's private key, which can only add payments, never read them.
func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if key == "" {
		key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	rows, _, err := s.db.Query(`SELECT id FROM users WHERE ingest_hash=?`, s.hash(key))
	if err != nil {
		oops(w, err)
		return
	}
	if len(rows) == 0 {
		fail(w, 401, "Unknown key.")
		return
	}
	user := rows[0][0].(int64)
	if !s.ingestLimit.ok(strconv.FormatInt(user, 10)) {
		fail(w, 429, "Too many messages.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
	if err != nil {
		fail(w, 413, "Message too long.")
		return
	}
	// Forwarder apps differ: accept JSON, a form, or plain text.
	text := string(body)
	var j map[string]any
	if json.Unmarshal(body, &j) == nil {
		for _, k := range []string{"text", "message", "body", "msg"} {
			if v, ok := j[k].(string); ok {
				text = v
				break
			}
		}
	} else if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if f, err := url.ParseQuery(text); err == nil {
			for _, k := range []string{"text", "message", "body", "msg"} {
				if v := f.Get(k); v != "" {
					text = v
					break
				}
			}
		}
	}
	if err := s.exec(`UPDATE users SET last_ingest=? WHERE id=?`, s.now().Unix(), user); err != nil {
		oops(w, err)
		return
	}
	s.savesms(w, user, text)
}

func (s *Server) savesms(w http.ResponseWriter, user int64, text string) {
	p, err := parseSMS(text, s.now())
	if err != nil {
		reply(w, map[string]any{"added": false, "reason": err.Error()})
		return
	}
	added, err := s.add(user, p)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, map[string]any{"added": added, "payment": p})
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(web, "web")
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /api/auth/code", s.requestCode)
	mux.HandleFunc("POST /api/auth/verify", s.verifyCode)
	mux.HandleFunc("POST /ingest", s.ingest)
	mux.HandleFunc("POST /ingest/{key}", s.ingest)

	mux.HandleFunc("GET /api/me", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows, _, err := s.db.Query(`SELECT phone, created, last_ingest, ingest_hash IS NOT NULL, avatar,
			COALESCE((SELECT MIN(t) FROM payments WHERE user_id=users.id),0) FROM users WHERE id=?`, u)
		if err != nil || len(rows) == 0 {
			oops(w, err)
			return
		}
		v := rows[0]
		reply(w, map[string]any{"phone": v[0], "created": v[1].(int64) * 1000, "lastIngest": v[2].(int64) * 1000, "linked": v[3].(int64) == 1, "avatar": v[4], "first": v[5]})
	}))
	mux.HandleFunc("PUT /api/avatar", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		var in struct{ ID *int }
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.ID == nil || *in.ID < 0 || *in.ID > 63 {
			fail(w, 400, "Pick one of the faces.")
			return
		}
		if err := s.exec(`UPDATE users SET avatar=? WHERE id=?`, *in.ID, u); err != nil {
			oops(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/payments", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		m, err := time.ParseInLocation("2006-01", r.URL.Query().Get("month"), ist)
		if err != nil {
			fail(w, 400, "Month must look like 2026-12.")
			return
		}
		rows, _, err := s.db.Query(`SELECT id,t,paise,who,cat,source,no_time FROM payments WHERE user_id=? AND t>=? AND t<? ORDER BY t`,
			u, m.UnixMilli(), m.AddDate(0, 1, 0).UnixMilli())
		if err != nil {
			oops(w, err)
			return
		}
		out := []Payment{}
		for _, v := range rows {
			out = append(out, Payment{Row: v[0].(int64), T: v[1].(int64), A: float64(v[2].(int64)) / 100,
				W: v[3].(string), C: v[4].(string), Source: v[5].(string), NoTime: v[6].(int64) == 1})
		}
		reply(w, out)
	}))
	mux.HandleFunc("POST /api/payments", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		var p Payment
		err := json.NewDecoder(r.Body).Decode(&p)
		p.W = strings.TrimSpace(p.W)
		// Dates from 2000 up to two days ahead.
		if err != nil || !(p.A >= 0.01 && p.A <= 1e8) || p.W == "" || len(p.W) > 80 || p.T < 946684800000 || p.T > s.now().Add(48*time.Hour).UnixMilli() {
			fail(w, 400, "Check the amount, name and date.")
			return
		}
		p.ID, p.Source, p.NoTime = "manual:"+rand.Text(), "manual", false
		if _, ok := categories[p.C]; !ok {
			p.C = "other"
		}
		if _, err := s.add(u, p); err != nil {
			oops(w, err)
			return
		}
		reply(w, map[string]bool{"added": true})
	}))
	mux.HandleFunc("DELETE /api/payments/{id}", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err := s.exec(`DELETE FROM payments WHERE id=? AND user_id=?`, id, u); err != nil {
			oops(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/sms", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		var in struct{ Text string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			fail(w, 400, "Paste the message.")
			return
		}
		s.savesms(w, u, in.Text)
	}))
	mux.HandleFunc("POST /api/import", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		ps, skipped, err := parseStatement(r.Body)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		n := 0
		for _, p := range ps {
			added, err := s.add(u, p)
			if err != nil {
				oops(w, err)
				return
			}
			if added {
				n++
			}
		}
		reply(w, map[string]int{"added": n, "skipped": skipped})
	}))
	mux.HandleFunc("POST /api/key", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		key := rand.Text()
		if err := s.exec(`UPDATE users SET ingest_hash=? WHERE id=?`, s.hash(key), u); err != nil {
			oops(w, err)
			return
		}
		reply(w, map[string]string{"key": key})
	}))
	mux.HandleFunc("POST /api/logout", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		c, _ := r.Cookie(cookie)
		if err := s.exec(`DELETE FROM sessions WHERE hash=?`, s.hash(c.Value)); err != nil {
			oops(w, err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", MaxAge: -1})
		reply(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("DELETE /api/account", s.signedIn(func(w http.ResponseWriter, r *http.Request, u int64) {
		if err := s.exec(`DELETE FROM users WHERE id=?`, u); err != nil {
			oops(w, err)
			return
		}
		reply(w, map[string]bool{"ok": true})
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			// Refuse writes that come from another website.
			if o := r.Header.Get("Origin"); o != "" && r.Method != "GET" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					fail(w, 403, "Wrong origin.")
					return
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		mux.ServeHTTP(w, r)
	})
}
