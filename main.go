package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	dev := os.Getenv("ORBIT_DEV") == "1"
	secret := os.Getenv("ORBIT_SECRET")
	send := Sender(consoleSender)
	addr := env("ORBIT_ADDR", ":"+env("PORT", "8080"))
	if dev {
		// Dev mode prints codes, so it only listens on this machine.
		addr = ":" + env("PORT", "8080")
		if secret == "" {
			secret = "dev-secret-not-for-production"
		}
	} else {
		if len(secret) < 32 {
			log.Fatal("set ORBIT_SECRET to at least 32 random characters (or ORBIT_DEV=1 to try it locally)")
		}
		url, body := os.Getenv("SMS_URL"), os.Getenv("SMS_BODY")
		if url == "" || body == "" {
			log.Fatal("set SMS_URL and SMS_BODY so sign-in codes can be sent")
		}
		send = httpSender(url, os.Getenv("SMS_AUTH_HEADER"), body)
	}
	db, err := openDB(env("ORBIT_DB", "orbit.db"))
	if err != nil {
		log.Fatal(err)
	}
	if err := db.migrate(); err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	s := newServer(db, []byte(secret), send)
	s.secure = !dev
	s.trustProxy = os.Getenv("TRUST_PROXY") == "1"
	log.Printf("Orbit listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Fatal(srv.ListenAndServe())
}
