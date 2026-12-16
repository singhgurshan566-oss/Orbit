package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	smsDebit   = regexp.MustCompile(`(?i)\b(debited|paid|sent|spent)\b`)
	smsIgnore  = regexp.MustCompile(`(?i)\b(otp|will be|requested|has requested|request money|failed|declined|reversed|refund(ed)?)\b`)
	smsNotMine = regexp.MustCompile(`(?i)\bis due\b|\bdue (on|date|by)\b|\breceived (your )?payment\b|\breceived your\b|\bsent (to )?you\b|\bpaid (to )?you\b`)
	smsPath    = regexp.MustCompile(`(?i)\bUPI/P2[AMP]/\d{12}/([^/\r\n]+)`)
	// Only a number labelled as a reference identifies a payment. Messages
	// also carry 12 digit helpline numbers.
	smsRef    = regexp.MustCompile(`(?i)\b(?:upi(?:/p2[amp])?|ref(?:erence)?\.?\s*(?:no|num|number|id)?|rrn|utr)\W{0,3}(\d{12})\b`)
	smsCredit = regexp.MustCompile(`(?i)\b(credited to (your|ur)|received in|received from)\b`)
	smsAmount = regexp.MustCompile(`(?i)(?:\brs\.?|\binr|₹)\s*([\d,]+(?:\.\d{1,2})?)`)
	smsBare   = regexp.MustCompile(`(?i)debited (?:by|for)\s*([\d,]+(?:\.\d{1,2})?)`)
	smsPayee  = regexp.MustCompile(`(?i)(?:\btrf to\b|\bto\b|\bat\b|;)\s+([a-z][\w .@&'-]*?)(?:\s+(?:on|ref|refno|upi|via|credited)\b|[.,;(](?:\s|$)|\s*$)`)
	smsDate   = regexp.MustCompile(`(?i)\b(\d{1,2})[-/ ]?(\d{2}|jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[-/ ]?(\d{4}|\d{2})\b`)
	smsClock  = regexp.MustCompile(`\b([01]?\d|2[0-3]):([0-5]\d)\b`)
)

var errNotPayment = errors.New("not a payment message")

// parseSMS turns a bank debit message into a payment. The message itself is
// never stored, because it usually carries account details.
func parseSMS(text string, now time.Time) (Payment, error) {
	var p Payment
	if !smsDebit.MatchString(text) || smsIgnore.MatchString(text) || smsCredit.MatchString(text) || smsNotMine.MatchString(text) {
		return p, errNotPayment
	}
	m := smsAmount.FindStringSubmatch(text)
	if m == nil {
		m = smsBare.FindStringSubmatch(text)
	}
	if m == nil {
		return p, errNotPayment
	}
	a, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil || a <= 0 || a > 1e8 || math.IsNaN(a) {
		return p, errNotPayment
	}
	who := "Unknown"
	for _, w := range smsPayee.FindAllStringSubmatch(text, -1) {
		name := strings.TrimSpace(w[1])
		if l := strings.ToLower(name); !strings.HasPrefix(l, "a/c") && !strings.HasPrefix(l, "your") && len(name) > 1 {
			who = name
			break
		}
	}
	if m := smsPath.FindStringSubmatch(text); m != nil {
		who = strings.TrimSpace(m[1])
	}
	who = clip(who)
	// The message is forwarded as it arrives, so "now" is a good time.
	t := now.In(ist)
	if d := smsDate.FindStringSubmatch(text); d != nil {
		mon, err := strconv.Atoi(d[2])
		if err != nil {
			mon = strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(d[2]))/3 + 1
		}
		day, _ := strconv.Atoi(d[1])
		year, _ := strconv.Atoi(d[3])
		if year < 100 {
			year += 2000
		}
		if mon >= 1 && mon <= 12 && day >= 1 && day <= 31 {
			t = time.Date(year, time.Month(mon), day, t.Hour(), t.Minute(), 0, 0, ist)
		}
	}
	if c := smsClock.FindStringSubmatch(text); c != nil {
		h, _ := strconv.Atoi(c[1])
		min, _ := strconv.Atoi(c[2])
		t = time.Date(t.Year(), t.Month(), t.Day(), h, min, 0, 0, ist)
	}
	id := ""
	if ref := smsRef.FindStringSubmatch(text); ref != nil {
		id = "ref:" + ref[1]
	} else {
		sum := sha256.Sum256([]byte(text + now.UTC().Format("2006-01-02 15:04")))
		id = fmt.Sprintf("sms:%x", sum[:12])
	}
	return Payment{ID: id, Source: "sms", T: t.UnixMilli(), A: a, W: who, C: categorize(who)}, nil
}
