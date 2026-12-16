package main

import (
	"strings"
	"time"
)

var ist = time.FixedZone("IST", 5*3600+1800)

// Payment is the shape every source is converted to.
type Payment struct {
	ID     string  `json:"-"` // stops the same payment being stored twice
	Row    int64   `json:"id"`
	Source string  `json:"source"`
	T      int64   `json:"t"` // unix milliseconds
	NoTime bool    `json:"noTime,omitempty"`
	A      float64 `json:"a"` // rupees
	W      string  `json:"w"`
	C      string  `json:"c"`
}

var categories = map[string][]string{
	"food":   {"swiggy", "zomato", "chai", "cafe", "restaurant", "canteen", "domino", "blinkit", "zepto"},
	"travel": {"uber", "ola", "rapido", "metro", "irctc", "petrol", "fuel"},
	"shop":   {"amazon", "flipkart", "myntra", "dmart", "ajio"},
	"bills":  {"jio", "airtel", "electric", "recharge", "netflix", "spotify", "bill", "rent"},
}

// categorize matches whole-word prefixes, so "ola" does not match "cola".
func categorize(who string) string {
	words := strings.FieldsFunc(strings.ToLower(who), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, c := range []string{"food", "travel", "shop", "bills"} {
		for _, k := range categories[c] {
			for _, w := range words {
				if strings.HasPrefix(w, k) {
					return c
				}
			}
		}
	}
	return "other"
}
