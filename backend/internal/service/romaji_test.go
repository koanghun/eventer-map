package service

import (
	"regexp"
	"strings"
	"testing"
)

func TestConvertRomajiReading(t *testing.T) {
	cases := []struct {
		query, reading string
		match          bool
	}{
		{"yonezu", "よねづけんし", true},
		{"Yonezu Kenshi", "よねづけんし", true},
		{"yonez", "よねづけんし", true},
		{"ＹＯＡＳＯＢＩ", "よあそび", true},
		{"aimyon", "あいみょん", true},
		{"ken", "けんし", true},
		{"ken", "けいすけ", false},
		{"kanna", "かんな", true},
		{"konnichiwa", "こんにちわ", true},
		{"shin'ya", "しんや", true},
		{"shimbashi", "しんばし", true},
		{"namba", "なんば", true},
		{"sammai", "さっまい", true},
		{"kitte", "きって", true},
		{"matcha", "まっちゃ", true},
		{"pafyu-mu", "ぱふゅーむ", true},
		{"jo", "ぢょ", true},
		{"zutto", "ずっと", true},
		{"zutto", "づっと", true},
		{"zuzu", "ずづ", true},
		{"zuzu", "ずぶ", false},
		{"tsujiya", "つじや", true},
		{"tsujiya", "やつじ", false},
		{"shi", "すし", false},
	}
	for _, c := range cases {
		r := convertRomajiReading(c.query)
		if r.Pattern == "" {
			t.Errorf("convertRomajiReading(%q) is empty, want a pattern", c.query)
			continue
		}
		// Mirrors the SQL: one of the LIKE prefixes, then the regex recheck.
		got := (strings.HasPrefix(c.reading, r.PrefixA) || strings.HasPrefix(c.reading, r.PrefixB)) &&
			regexp.MustCompile(r.Pattern).MatchString(c.reading)
		if got != c.match {
			t.Errorf("%+v for %q matched %q = %v, want %v", r, c.query, c.reading, got, c.match)
		}
	}

	for _, q := range []string{"", "k", "米津", "Mrs. GREEN", "official髭男dism", "back number", "kinggnu"} {
		if r := convertRomajiReading(q); r != (romajiReading{}) {
			t.Errorf("convertRomajiReading(%q) = %+v, want zero", q, r)
		}
	}
}
