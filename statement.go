package main

import (
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var refField = regexp.MustCompile(`^\d{12}$`)

// narrationRef finds the UPI reference in "UPI/DR/<ref>/NAME/..." narrations.
func narrationRef(s string) string {
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(s)), "UPI") {
		return ""
	}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' }) {
		if p := strings.TrimSpace(part); refField.MatchString(p) {
			return p
		}
	}
	return ""
}

// clip keeps names short without cutting a character in half.
func clip(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60])
	}
	return s
}

var dateLayouts = []string{"02/01/2006", "02/01/06", "02-01-2006", "02-01-06", "2006-01-02", "02-Jan-2006", "02-Jan-06", "02 Jan 2006", "2 Jan 2006"}
var timeLayouts = []string{"15:04:05", "15:04", "03:04 PM", "3:04 PM"}

func find(head []string, names ...string) int {
	for _, n := range names {
		for i, h := range head {
			if strings.Contains(h, n) {
				return i
			}
		}
	}
	return -1
}

// parseStatement reads a bank statement CSV and returns the debits.
// Lines above the header row (account details) are skipped.
func parseStatement(r io.Reader) (out []Payment, skipped int, err error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, 0, err
	}
	date, desc, debit, clock := -1, -1, -1, -1
	start := 0
	for n, row := range rows {
		head := make([]string, len(row))
		for i, h := range row {
			head[i] = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		}
		date = find(head, "txn date", "transaction date", "date")
		desc = find(head, "narration", "description", "particulars", "remarks")
		debit = find(head, "debit", "withdrawal")
		clock = find(head, "time")
		if date >= 0 && desc >= 0 && debit >= 0 {
			start = n + 1
			break
		}
	}
	if start == 0 {
		return nil, 0, errors.New("no header row with date, description and debit/withdrawal columns")
	}
	seen := map[string]int{}
	for _, row := range rows[start:] {
		if len(row) <= max(date, desc, debit) {
			continue
		}
		amt := strings.TrimSpace(strings.ReplaceAll(row[debit], ",", ""))
		a, err := strconv.ParseFloat(amt, 64)
		if err != nil || a <= 0 || math.IsInf(a, 0) || math.IsNaN(a) {
			continue // credit rows, blanks, footers
		}
		var day time.Time
		ok := false
		for _, l := range dateLayouts {
			if d, e := time.ParseInLocation(l, strings.TrimSpace(row[date]), ist); e == nil {
				day, ok = d, true
				break
			}
		}
		if !ok {
			skipped++
			continue
		}
		noTime := true
		if clock >= 0 && clock < len(row) && clock != date {
			for _, l := range timeLayouts {
				if c, e := time.Parse(l, strings.ToUpper(strings.TrimSpace(row[clock]))); e == nil {
					day = day.Add(time.Duration(c.Hour())*time.Hour + time.Duration(c.Minute())*time.Minute)
					noTime = false
					break
				}
			}
		}
		if noTime {
			day = day.Add(12 * time.Hour)
		}
		who := clip(payee(row[desc]))
		// Identical rows within one file are separate payments, so number them.
		key := strings.Join(row, "|")
		seen[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s#%d", key, seen[key])))
		id := fmt.Sprintf("statement:%x", sum[:12])
		if ref := narrationRef(row[desc]); ref != "" {
			id = "ref:" + ref // same ID as the SMS for this payment
		}
		out = append(out, Payment{
			ID: id, Source: "statement",
			T: day.UnixMilli(), NoTime: noTime, A: a, W: who, C: categorize(who),
		})
	}
	return out, skipped, nil
}

// payee pulls the name out of narrations like "UPI/DR/4123/SWIGGY/YESB/x@ybl".
func payee(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(strings.ToUpper(s), "UPI") {
		return s
	}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' }) {
		p := strings.TrimSpace(part)
		u := strings.ToUpper(p)
		if u == "UPI" || u == "DR" || u == "P2M" || u == "P2A" || u == "P2P" || len(p) < 3 {
			continue
		}
		if _, err := strconv.Atoi(p); err == nil {
			continue
		}
		return p
	}
	return s
}
