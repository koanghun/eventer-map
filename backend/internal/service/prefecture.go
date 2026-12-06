package service

import (
	"regexp"
	"strings"
)

// prefectures lists Japan's prefectures in JIS X 0401 order (index+1 = code).
var prefectures = [...]struct{ ja, romaji, ko string }{
	{"北海道", "Hokkaido", "홋카이도"}, {"青森県", "Aomori", "아오모리현"}, {"岩手県", "Iwate", "이와테현"},
	{"宮城県", "Miyagi", "미야기현"}, {"秋田県", "Akita", "아키타현"}, {"山形県", "Yamagata", "야마가타현"},
	{"福島県", "Fukushima", "후쿠시마현"}, {"茨城県", "Ibaraki", "이바라키현"}, {"栃木県", "Tochigi", "도치기현"},
	{"群馬県", "Gunma", "군마현"}, {"埼玉県", "Saitama", "사이타마현"}, {"千葉県", "Chiba", "지바현"},
	{"東京都", "Tokyo", "도쿄도"}, {"神奈川県", "Kanagawa", "가나가와현"}, {"新潟県", "Niigata", "니가타현"},
	{"富山県", "Toyama", "도야마현"}, {"石川県", "Ishikawa", "이시카와현"}, {"福井県", "Fukui", "후쿠이현"},
	{"山梨県", "Yamanashi", "야마나시현"}, {"長野県", "Nagano", "나가노현"}, {"岐阜県", "Gifu", "기후현"},
	{"静岡県", "Shizuoka", "시즈오카현"}, {"愛知県", "Aichi", "아이치현"}, {"三重県", "Mie", "미에현"},
	{"滋賀県", "Shiga", "시가현"}, {"京都府", "Kyoto", "교토부"}, {"大阪府", "Osaka", "오사카부"},
	{"兵庫県", "Hyogo", "효고현"}, {"奈良県", "Nara", "나라현"}, {"和歌山県", "Wakayama", "와카야마현"},
	{"鳥取県", "Tottori", "돗토리현"}, {"島根県", "Shimane", "시마네현"}, {"岡山県", "Okayama", "오카야마현"},
	{"広島県", "Hiroshima", "히로시마현"}, {"山口県", "Yamaguchi", "야마구치현"}, {"徳島県", "Tokushima", "도쿠시마현"},
	{"香川県", "Kagawa", "가가와현"}, {"愛媛県", "Ehime", "에히메현"}, {"高知県", "Kochi", "고치현"},
	{"福岡県", "Fukuoka", "후쿠오카현"}, {"佐賀県", "Saga", "사가현"}, {"長崎県", "Nagasaki", "나가사키현"},
	{"熊本県", "Kumamoto", "구마모토현"}, {"大分県", "Oita", "오이타현"}, {"宮崎県", "Miyazaki", "미야자키현"},
	{"鹿児島県", "Kagoshima", "가고시마현"}, {"沖縄県", "Okinawa", "오키나와현"},
}

var (
	prefectureNativeRe *regexp.Regexp
	prefectureRomajiRe *regexp.Regexp
	prefectureCodes    = map[string]int{}
	macronReplacer     = strings.NewReplacer("ō", "o", "Ō", "O", "ū", "u", "Ū", "U")
)

func init() {
	native := make([]string, 0, len(prefectures)*3)
	romaji := make([]string, 0, len(prefectures))
	for i, p := range prefectures {
		code := i + 1
		simplified := strings.Replace(p.ja, "県", "县", 1)
		for _, name := range []string{p.ja, simplified, p.ko} {
			if _, dup := prefectureCodes[name]; !dup {
				prefectureCodes[name] = code
				native = append(native, regexp.QuoteMeta(name))
			}
		}
		prefectureCodes[strings.ToLower(p.romaji)] = code
		romaji = append(romaji, p.romaji)
	}
	prefectureNativeRe = regexp.MustCompile(strings.Join(native, "|"))
	prefectureRomajiRe = regexp.MustCompile(`(?i)\b(` + strings.Join(romaji, "|") + `)\b`)
}

// prefectureCodeFromAddress extracts the JIS prefecture code (1-47) from a venue address
// written in Japanese, Chinese, Korean or romaji; it returns 0 when none is found.
// Native names carry a 都/道/府/県 suffix and win over romaji. Romaji addresses list
// small-to-large areas, so the last match is the prefecture (e.g. "Fukushima, Osaka").
func prefectureCodeFromAddress(address string) int {
	if m := prefectureNativeRe.FindString(address); m != "" {
		return prefectureCodes[m]
	}
	matches := prefectureRomajiRe.FindAllString(macronReplacer.Replace(address), -1)
	if len(matches) == 0 {
		return 0
	}
	return prefectureCodes[strings.ToLower(matches[len(matches)-1])]
}
