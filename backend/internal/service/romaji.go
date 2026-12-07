package service

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

var romajiKana = map[string]string{
	"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お",
	"ka": "か", "ki": "き", "ku": "く", "ke": "け", "ko": "こ",
	"ga": "が", "gi": "ぎ", "gu": "ぐ", "ge": "げ", "go": "ご",
	"sa": "さ", "si": "し", "shi": "し", "su": "す", "se": "せ", "so": "そ",
	"za": "ざ", "zi": "[じぢ]", "ji": "[じぢ]", "zu": "[ずづ]", "ze": "ぜ", "zo": "ぞ",
	"ta": "た", "ti": "ち", "chi": "ち", "tu": "つ", "tsu": "つ", "te": "て", "to": "と",
	"da": "だ", "di": "ぢ", "du": "づ", "de": "で", "do": "ど",
	"na": "な", "ni": "に", "nu": "ぬ", "ne": "ね", "no": "の",
	"ha": "は", "hi": "ひ", "hu": "ふ", "fu": "ふ", "he": "へ", "ho": "ほ",
	"ba": "ば", "bi": "び", "bu": "ぶ", "be": "べ", "bo": "ぼ",
	"pa": "ぱ", "pi": "ぴ", "pu": "ぷ", "pe": "ぺ", "po": "ぽ",
	"ma": "ま", "mi": "み", "mu": "む", "me": "め", "mo": "も",
	"ya": "や", "yu": "ゆ", "yo": "よ",
	"ra": "ら", "ri": "り", "ru": "る", "re": "れ", "ro": "ろ",
	"wa": "わ", "wi": "うぃ", "we": "うぇ", "wo": "を",
	"va": "ゔぁ", "vi": "ゔぃ", "vu": "ゔ", "ve": "ゔぇ", "vo": "ゔぉ",
	"fa": "ふぁ", "fi": "ふぃ", "fe": "ふぇ", "fo": "ふぉ",
	"je": "[じぢ]ぇ", "fya": "ふゃ", "fyu": "ふゅ", "fyo": "ふょ", "she": "しぇ", "che": "ちぇ",
	"thi": "てぃ", "dhi": "でぃ",
	"kya": "きゃ", "kyu": "きゅ", "kyo": "きょ",
	"gya": "ぎゃ", "gyu": "ぎゅ", "gyo": "ぎょ",
	"sha": "しゃ", "shu": "しゅ", "sho": "しょ", "sya": "しゃ", "syu": "しゅ", "syo": "しょ",
	"ja": "[じぢ]ゃ", "ju": "[じぢ]ゅ", "jo": "[じぢ]ょ", "jya": "[じぢ]ゃ", "jyu": "[じぢ]ゅ", "jyo": "[じぢ]ょ",
	"zya": "[じぢ]ゃ", "zyu": "[じぢ]ゅ", "zyo": "[じぢ]ょ",
	"cha": "ちゃ", "chu": "ちゅ", "cho": "ちょ", "tya": "ちゃ", "tyu": "ちゅ", "tyo": "ちょ",
	"nya": "にゃ", "nyu": "にゅ", "nyo": "にょ",
	"hya": "ひゃ", "hyu": "ひゅ", "hyo": "ひょ",
	"bya": "びゃ", "byu": "びゅ", "byo": "びょ",
	"pya": "ぴゃ", "pyu": "ぴゅ", "pyo": "ぴょ",
	"mya": "みゃ", "myu": "みゅ", "myo": "みょ",
	"rya": "りゃ", "ryu": "りゅ", "ryo": "りょ",
	"xa": "ぁ", "xi": "ぃ", "xu": "ぅ", "xe": "ぇ", "xo": "ぉ",
	"la": "ぁ", "li": "ぃ", "lu": "ぅ", "le": "ぇ", "lo": "ぉ",
	"xya": "ゃ", "xyu": "ゅ", "xyo": "ょ", "lya": "ゃ", "lyu": "ゅ", "lyo": "ょ",
	"xtu": "っ", "ltu": "っ",
	"-": "ー",
}

func isRomajiVowel(c byte) bool {
	return c == 'a' || c == 'i' || c == 'u' || c == 'e' || c == 'o'
}

// romajiReading is a romaji query converted for prefix-matching artists.hiragana. Pattern is a
// '^'-anchored POSIX regex in which "zu"/"ji" match both ず/づ and じ/ぢ (Hepburn spells them alike).
// PostgreSQL cannot index a multibyte regex prefix, so PrefixA/PrefixB are the literal prefixes up to
// the first such ambiguity, for indexable LIKE matching; Pattern only rechecks those rows.
type romajiReading struct {
	PrefixA, PrefixB, Pattern string
}

// convertRomajiReading converts a romaji query (Hepburn, Kunrei or IME spelling). A trailing incomplete
// syllable ("yonez") is dropped so the prefix still matches while the user is typing. It returns the
// zero value if the query is not romaji.
func convertRomajiReading(query string) romajiReading {
	kana := romajiKanaPattern(query)
	if kana == "" {
		return romajiReading{}
	}
	r := romajiReading{PrefixA: kana, PrefixB: kana, Pattern: "^" + kana}
	if open := strings.IndexByte(kana, '['); open >= 0 {
		alts := []rune(kana[open+1 : open+strings.IndexByte(kana[open:], ']')])
		r.PrefixA = kana[:open] + string(alts[0])
		r.PrefixB = kana[:open] + string(alts[1])
	}
	return r
}

func romajiKanaPattern(query string) string {
	s := strings.ToLower(norm.NFKC.String(query))
	s = strings.Join(strings.Fields(s), "")
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && c != '-' && c != '\'' {
			return ""
		}
	}

	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\'' {
			i++
			continue
		}
		if i+1 < len(s) {
			next := s[i+1]
			// Doubled consonant (and Hepburn "tch") is a small tsu: "kitte", "matcha".
			if c != 'n' && !isRomajiVowel(c) && c != '-' && (next == c || (c == 't' && next == 'c')) {
				b.WriteString("っ")
				i++
				continue
			}
			// Syllabic n: "n'", n before a consonant other than y, or IME "nn" not followed by a
			// vowel ("kanna" is かんな); Hepburn "m" before b/p ("mm" is a small tsu, as in IME).
			if (c == 'n' && (next == '\'' || (!isRomajiVowel(next) && next != 'y'))) ||
				(c == 'm' && (next == 'b' || next == 'p')) {
				b.WriteString("ん")
				i++
				if next == '\'' || (next == 'n' && (i+1 >= len(s) || !(isRomajiVowel(s[i+1]) || s[i+1] == 'y'))) {
					i++
				}
				continue
			}
		} else if c == 'n' {
			b.WriteString("ん")
			break
		}
		matched := false
		for size := 3; size >= 1; size-- {
			if i+size > len(s) {
				continue
			}
			if kana, ok := romajiKana[s[i:i+size]]; ok {
				b.WriteString(kana)
				i += size
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		// Only consonants with no vowel yet may remain: an incomplete final syllable.
		for j := i; j < len(s); j++ {
			if isRomajiVowel(s[j]) || s[j] == '-' {
				return ""
			}
		}
		break
	}
	return b.String()
}
