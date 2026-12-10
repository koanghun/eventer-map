package harvest

import (
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 12, 10, 12, 0, 0, 0, jst)

const page = `SCHEDULE
2026.12.20 (日) 夜明けのシグナル ワンマンライブ「朝焼け」
会場：渋谷ＷＷＷ Ｘ
出演：夜明けのシグナル
OPEN 18:00 / START 18:30
12/27 ミルキーステップ 冬の定期公演
会場：秋葉原CLUB GOODMAN 開演19時`

func TestGroundKeepsOnlyStatedFacts(t *testing.T) {
	c := Candidate{
		Title: "夜明けのシグナル ワンマンライブ「朝焼け」", Date: "2026-12-20", Venue: "渋谷WWW X",
		Artists: []string{"夜明けのシグナル", "ゲスト未定バンド"}, Open: "18:00", Start: "18:30",
	}
	f, err := Ground(c, page, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if f.Venue != "渋谷WWW X" || f.Open != "18:00" || f.Start != "18:30" || !f.Date.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, jst)) {
		t.Fatalf("fact = %+v", f)
	}
	if len(f.Artists) != 1 || f.Artists[0] != "夜明けのシグナル" {
		t.Fatalf("artists = %v, want the invented one dropped", f.Artists)
	}
}

func TestGroundYearlessDateAndJapaneseTime(t *testing.T) {
	c := Candidate{Title: "ミルキーステップ 冬の定期公演", Date: "2026-12-27", Venue: "秋葉原CLUB GOODMAN", Start: "19:00", Open: "18:30"}
	f, err := Ground(c, page, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if f.Start != "19:00" {
		t.Fatalf("start = %q, want 19:00 from 開演19時", f.Start)
	}
	if f.Open != "" {
		t.Fatalf("open = %q, want dropped: 18:30 belongs to the previous event", f.Open)
	}
}

func TestGroundRejects(t *testing.T) {
	ok := Candidate{Title: "夜明けのシグナル ワンマンライブ「朝焼け」", Date: "2026-12-20", Venue: "渋谷WWW X"}
	cases := map[string]func(c *Candidate){
		"invented title":     func(c *Candidate) { c.Title = "夜明けのシグナル 追加公演" },
		"wrong date":         func(c *Candidate) { c.Date = "2026-12-21" },
		"date of other show": func(c *Candidate) { c.Date = "2026-12-27" },
		"past date":          func(c *Candidate) { c.Date = "2026-12-10" },
		"too far ahead":      func(c *Candidate) { c.Date = "2028-12-20" },
		"bad date":           func(c *Candidate) { c.Date = "12/20" },
		"invented venue":     func(c *Candidate) { c.Venue = "Zepp Shinjuku" },
		"no venue":           func(c *Candidate) { c.Venue = "" },
		"one-rune title":     func(c *Candidate) { c.Title = "夜" },
	}
	for name, mutate := range cases {
		c := ok
		mutate(&c)
		if _, err := Ground(c, page, "", today); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestGroundFarDateDoesNotCount(t *testing.T) {
	far := "2026.12.20 別のイベント\n" + strings.Repeat("あ", nearRunes+10) + "\n遠いタイトルのライブ 会場：渋谷WWW X"
	c := Candidate{Title: "遠いタイトルのライブ", Date: "2026-12-20", Venue: "渋谷WWW X"}
	if _, err := Ground(c, far, "", today); err == nil {
		t.Fatal("a date far from the title was accepted")
	}
}

func TestGroundJapaneseTimeFollowedByNextDate(t *testing.T) {
	p := "12/27 ツーマン 会場：渋谷WWW X 開場 18時 / 開演 18時30分\n2027.01.10 新春フェス"
	c := Candidate{Title: "ツーマン", Date: "2026-12-27", Venue: "渋谷WWW X", Open: "18:00", Start: "18:30"}
	f, err := Ground(c, p, "", today)
	if err != nil || f.Open != "18:00" || f.Start != "18:30" {
		t.Fatalf("fact = %+v, err = %v; want 18:00/18:30", f, err)
	}
	if g, _ := Ground(Candidate{Title: "ツーマン", Date: "2026-12-27", Venue: "渋谷WWW X", Start: "18:03"}, "12/27 ツーマン 渋谷WWW X START 18:030", "", today); g.Start != "" {
		t.Fatal("18:03 matched inside 18:030")
	}
}

func TestGroundTimeOfNextEventIsNotBorrowed(t *testing.T) {
	p := "12/20 ライブA 会場：渋谷WWW X\n12/21 ライブB OPEN 17:00"
	c := Candidate{Title: "ライブA", Date: "2026-12-20", Venue: "渋谷WWW X", Open: "17:00"}
	f, err := Ground(c, p, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if f.Open != "" {
		t.Fatalf("open = %q, want dropped: 17:00 is after the next event's date", f.Open)
	}
}

func TestGroundDateIsNotPartOfALongerNumber(t *testing.T) {
	p := "2/11 公演 ライブA 会場：渋谷WWW X"
	c := Candidate{Title: "ライブA", Date: "2027-01-01", Venue: "渋谷WWW X"}
	if _, err := Ground(c, p, "", today); err == nil {
		t.Fatal("1/1 matched inside 2/11")
	}
}

func TestGroundFixedVenue(t *testing.T) {
	p := "2026.12.20 ワンマンライブ"
	c := Candidate{Title: "ワンマンライブ", Date: "2026-12-20", Venue: "どこか"}
	f, err := Ground(c, p, "渋谷WWW X", today)
	if err != nil || f.Venue != "渋谷WWW X" {
		t.Fatalf("fact = %+v, err = %v; want the source's venue", f, err)
	}
}

func TestParse(t *testing.T) {
	got, err := Parse("```json\n{\"events\":[{\"title\":\"A\",\"date\":\"2026-12-20\",\"venue\":\"V\",\"artists\":[\"X\"]}]}\n```")
	if err != nil || len(got) != 1 || got[0].Artists[0] != "X" {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
	if _, err := Parse("not json"); err == nil {
		t.Fatal("garbage parsed")
	}
}

func TestExtractMessagesTruncatesPage(t *testing.T) {
	msgs := ExtractMessages(today, "https://example.com", strings.Repeat("あ", MaxPageRunes+100))
	if n := len([]rune(msgs[1].Content)); n > MaxPageRunes+100 {
		t.Fatalf("user message is %d runes; page not truncated", n)
	}
	if !strings.Contains(msgs[0].Content, "2026-12-10") {
		t.Fatal("today missing from the prompt")
	}
}

func TestGroundNamesMustBeInTheEventsOwnEntry(t *testing.T) {
	p := "12/20 ライブA 会場：渋谷WWW X 出演：バンドA\n12/27 ライブB 会場：梅田CLUB QUATTRO 出演：バンドB"
	if _, err := Ground(Candidate{Title: "ライブA", Date: "2026-12-20", Venue: "梅田CLUB QUATTRO"}, p, "", today); err == nil {
		t.Fatal("venue of the next event accepted")
	}
	f, err := Ground(Candidate{Title: "ライブA", Date: "2026-12-20", Venue: "渋谷WWW X", Artists: []string{"バンドA", "バンドB"}}, p, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Artists) != 1 || f.Artists[0] != "バンドA" {
		t.Fatalf("artists = %v, want only バンドA", f.Artists)
	}
	if f.Entry == "" || strings.Contains(f.Entry, "ライブb") {
		t.Fatalf("entry = %q, want ライブA's entry only", f.Entry)
	}
}

func TestGroundYearlessDateMapsToOneYear(t *testing.T) {
	p := "12/11 ライブA 会場：渋谷WWW X"
	if _, err := Ground(Candidate{Title: "ライブA", Date: "2027-12-11", Venue: "渋谷WWW X"}, p, "", today); err == nil {
		t.Fatal("12/11 accepted as next year's 12/11")
	}
	if _, err := Ground(Candidate{Title: "ライブA", Date: "2026-12-11", Venue: "渋谷WWW X"}, p, "", today); err != nil {
		t.Fatal(err)
	}
}

func TestGroundDropsOpenAfterStart(t *testing.T) {
	p := "12/20 昼夜公演 会場：渋谷WWW X 昼 OPEN 12:00 START 12:30 夜 OPEN 17:00 START 17:30"
	f, err := Ground(Candidate{Title: "昼夜公演", Date: "2026-12-20", Venue: "渋谷WWW X", Open: "17:00", Start: "12:30"}, p, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if f.Open != "" || f.Start != "" {
		t.Fatalf("open/start = %q/%q, want both dropped", f.Open, f.Start)
	}
}

func TestGroundIgnoresTextTheLLMDidNotSee(t *testing.T) {
	p := strings.Repeat("あ", MaxPageRunes) + "\n12/20 ライブA 会場：渋谷WWW X"
	if _, err := Ground(Candidate{Title: "ライブA", Date: "2026-12-20", Venue: "渋谷WWW X"}, p, "", today); err == nil {
		t.Fatal("grounded on text beyond the extraction window")
	}
}

// Zero-padded 08 and 09 must parse as decimal (fmt.Sscan reads them as invalid octal).
func TestGroundZeroPaddedEightsAndNines(t *testing.T) {
	for _, d := range []string{"2027-08-09", "2027-09-08", "2027-01-08"} {
		p := strings.ReplaceAll(d, "-", ".") + " ライブA 会場：渋谷WWW X"
		if _, err := Ground(Candidate{Title: "ライブA", Date: d, Venue: "渋谷WWW X"}, p, "", today); err != nil {
			t.Errorf("%s: %v", d, err)
		}
	}
}

func TestGroundBareHourNeedsNoMinutesAfter(t *testing.T) {
	for _, p := range []string{"12/27 ツーマン 渋谷WWW X 開演18時30分", "12/27 ツーマン 渋谷WWW X 開演18時半"} {
		c := Candidate{Title: "ツーマン", Date: "2026-12-27", Venue: "渋谷WWW X", Start: "18:00"}
		if f, err := Ground(c, p, "", today); err != nil || f.Start != "" {
			t.Fatalf("%q: start = %q, err = %v; want 18:00 rejected", p, f.Start, err)
		}
	}
}
