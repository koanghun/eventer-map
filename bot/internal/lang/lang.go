// Package lang tells which of the site's languages a post is written in.
package lang

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/encoding/japanese"
)

type Lang string

const (
	Japanese Lang = "ja"
	Korean   Lang = "ko"
	English  Lang = "en"
	Chinese  Lang = "zh"
)

var (
	eucjp   = japanese.EUCJP.NewEncoder()
	mention = regexp.MustCompile(`[@＠]\S+`)
	word    = regexp.MustCompile(`[a-z]+`)

	// englishWords are words that artist names and Japanese posts rarely contain in pairs.
	englishWords = wordSet(`i you we they he she it my your our this that is are am was were be been have has had do does did
		can will would could should the a an and but so to for of in on at with from what when where who how why
		love like want going go see hope thanks thank please hi hello hey nice great good cute best really too very much`)
)

// Chinese function characters: one that Japanese never uses settles it; those Japanese shares in
// compounds (目的, 終了, 我慢) need a second one.
const (
	chineseOnly   = "你您她它们們这這哪吗嗎呢吧啊呀啦很谢"
	chineseShared = "我的了是也在想去不会會有好都和就看"
)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// InJIS reports whether Japanese text can contain the Han character r; simplified Chinese forms mostly fail.
func InJIS(r rune) bool {
	_, err := eucjp.String(string(r))
	return err == nil
}

// Detect returns the language of post, or Japanese, the mascot's own, when it cannot tell.
// Event and artist names keep their script in any language, so hiragana rather than katakana
// marks Japanese.
func Detect(post string) Lang {
	post = mention.ReplaceAllString(post, " ")
	var hangul, hiragana, katakana, han int
	only := false
	shared := map[rune]bool{}
	for _, r := range post {
		switch {
		case unicode.Is(unicode.Hangul, r):
			hangul++
		case unicode.Is(unicode.Hiragana, r):
			hiragana++
		case unicode.Is(unicode.Katakana, r):
			katakana++
		case unicode.Is(unicode.Han, r):
			han++
			if strings.ContainsRune(chineseOnly, r) || !InJIS(r) {
				only = true
			}
			if strings.ContainsRune(chineseShared, r) {
				shared[r] = true
			}
		}
	}
	if hangul > hiragana {
		return Korean
	}
	if hiragana > 0 {
		return Japanese
	}
	if only || len(shared) >= 2 {
		return Chinese
	}
	english := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(post), -1) {
		if englishWords[w] {
			english[w] = true
		}
	}
	if len(english) >= 2 || (len(english) == 1 && katakana+han == 0) {
		return English
	}
	return Japanese
}
