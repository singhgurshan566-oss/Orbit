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
	public := os.Getenv("ORBIT_PUBLIC") == "1"
	secret := os.Getenv("ORBIT_SECRET")
	send := Sender(consoleSender)
	addr := env("ORBIT_ADDR", ":"+env("PORT", "8080"))

	// A public deployment must always use a strong secret, even when using
	// console-delivered OTPs for a small private test.
	if public || !dev {
		if len(secret) < 32 {
			log.Fatal("set ORBIT_SECRET to at least 32 random characters")
		}
	}
	if secret == "" {
		secret = "dev-secret-not-for-production"
	}
	if !dev {
		url, body := os.Getenv("SMS_URL"), os.Getenv("SMS_BODY")
		if url == "" || body == "" {
			log.Fatal("set SMS_URL and SMS_BODY so sign-in codes can be sent, or ORBIT_DEV=1 for private testing")
		}
		send = httpSender(url, os.Getenv("SMS_AUTH_HEADER"), body)
	}

	db, err := openDB(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err := db.migrate(); err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	s := newServer(db, []byte(secret), send)
	s.secure = public || !dev
	s.trustProxy = public || os.Getenv("TRUST_PROXY") == "1"
	log.Printf("Orbit listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Fatal(srv.ListenAndServe())
}
