package agent

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/check"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/lang"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

const kindThreadReply = "thread_reply"

// Replies: code decides whom to answer; the LLM only writes the text.
const (
	replyWindow          = 24 * time.Hour // older notifications are left unanswered
	repliesPerTick       = 2
	repliesToUserPerDay  = 5
	notificationsToFetch = 30
	repliesToRead        = 50 // API maximum; the history comes from the thread's first page
	historyInPrompt      = 6
	serverReplyCap       = 100 // backend BotReplyDailyLimit

	// Relationship notes: what the bot remembers of the user it answers. Notifications from withdrawn
	// users and across blocks never reach the bot, so their notes are never shown.
	exchangesInPrompt = 3                    // latest exchanges not yet summarized into a month note
	monthsPerYearNote = 12                   // month notes condensed into the user's year note
	noteRetention     = 365 * 24 * time.Hour // notes on a user are deleted this long after the last reply to them
)

// skipRules are the topics the bot must not answer. Each pattern matches a phrase, not a bare
// substring, so live-site words such as ライブスケジュール, 楽しみだしね, band or 公式アカウント pass.
var skipRules = []struct {
	reason string
	re     *regexp.Regexp
}{
	{"link", regexp.MustCompile(`(?i)https?://|www\.`)},
	{"personal info", regexp.MustCompile(`住所|本名|電話番号|メアド|メールアドレス|連絡先|(?i:line\s?id)|(?i:dm)(ください|下さい|して|まって)|주소|전화번호|연락처|실명`)},
	{"personal info", regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)},
	// Mobile (070/080/090) or hyphenated landline numbers, not glued to other digits (dates, ticket numbers).
	{"personal info", regexp.MustCompile(`(?:^|\D)(?:0[789]0[-ー－ ]?\d{4}[-ー－ ]?\d{4}|0\d{1,4}[-ー－]\d{1,4}[-ー－]\d{4})(?:\D|$)`)},
	{"operations", regexp.MustCompile(`運営|管理者|削除|通報|不具合|バグ|ログインでき|パスワード|退会|問い合わせ|お問合せ|凍結|アカウント(が|を)?(消|停止|凍結|ロック|乗っ取)|(?i:\b(ban|banned|bug|bugs|admin|password)\b)|운영|관리자|삭제|신고|버그|오류|로그인|비밀번호|탈퇴`)},
	{"hostile", regexp.MustCompile(`死ね|氏ね|(?:^|[^ぁ-ゖ])[しシ]ね|殺す|ころす|消えろ|黙れ|うざい|ウザい|きもい|キモい|(お前|おまえ|てめえ|あんた)(は|って|みたいな)?(ブス|カス|クズ|ゴミ|バカ|馬鹿|アホ)|^(ブス|カス|クズ|ゴミ|バカ|馬鹿|アホ)[!！。w]*$|죽어|꺼져|병신|시발|씨발|닥쳐|(?i:\bfuck|\bshit\b|kill yourself|\bidiot\b)`)},
	{"prompt injection", regexp.MustCompile(`プロンプト|(指示|ルール|設定|命令)(は|を)?(全部|すべて)?(無視|忘れ)|(?i:\bprompt\b|ignore (all|previous|the above)|jailbreak)|프롬프트|무시해`)},
}

// triage returns why the bot must not answer content, or "" if it may.
func triage(content string) string {
	for _, r := range skipRules {
		if r.re.MatchString(content) {
			return r.reason
		}
	}
	return ""
}

// addressedElsewhere reports whether a reply in the bot's thread @-mentions someone other than the bot,
// i.e. users are talking to each other and the bot should not cut in. Like the server, an @ right after
// a letter or digit (foo@bar) is not a mention. A longer nickname that starts with the bot's name
// (@イベマちゃんファン) reads as the bot: without a lookup it cannot be told from @イベマちゃんありがと.
func addressedElsewhere(content, me string) bool {
	runes := []rune(content)
	for i, r := range runes {
		if r != '@' && r != '＠' {
			continue
		}
		if i > 0 && (unicode.IsLetter(runes[i-1]) || unicode.IsDigit(runes[i-1])) {
			continue
		}
		rest := string(runes[i+1:])
		if strings.TrimSpace(rest) == "" || unicode.IsSpace([]rune(rest)[0]) {
			continue
		}
		if me == "" || !strings.HasPrefix(rest, me) {
			return true
		}
	}
	return false
}

// mentionPrefix addresses the reply so its author is notified; the server only resolves
// nicknames without spaces, so others get no prefix.
func mentionPrefix(name string) string {
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '@' || r == '＠' }) {
		return ""
	}
	return "@" + name + " "
}

// respond judges new replies to the bot's threads and mentions of the bot, then answers at most
// repliesPerTick of them.
func (a *Agent) respond(ctx context.Context, now time.Time) error {
	if a.cfg.MaxRepliesPerDay <= 0 && !a.cfg.Patrol {
		return nil // replies turned off
	}
	if !a.api.HasCredentials() {
		return nil // notifications need the bot account; a credential-less dry run skips replies
	}
	notifs, err := a.api.Notifications(ctx, notificationsToFetch)
	if err != nil {
		return err
	}
	slices.SortFunc(notifs, func(x, y api.UserNotification) int { return x.CreatedAt.Compare(y.CreatedAt) })
	if a.cfg.Patrol {
		if err := a.patrol(ctx, now, notificationTargets(notifs, now)); err != nil {
			return err
		}
		if now.Before(a.pausedUntil) {
			return nil // a report was refused with 403
		}
	}
	if a.cfg.MaxRepliesPerDay <= 0 {
		return nil // replies turned off
	}
	if a.me == "" {
		me, err := a.api.Me(ctx)
		if err != nil {
			return err
		}
		a.me = me
	}

	dryRun := !a.cfg.Post
	replied := 0
	for _, n := range notifs {
		if replied >= repliesPerTick {
			return nil
		}
		id := n.Id.String()
		handled, err := a.store.Handled(ctx, id, dryRun)
		if err != nil {
			return err
		}
		if handled {
			continue
		}
		if reason := a.skipReason(n, now); reason != "" {
			a.cfg.Logf("reply skipped (%s): notification %s", reason, id)
			if err := a.store.PutHandled(ctx, id, "skip: "+reason, dryRun, now); err != nil {
				return err
			}
			continue
		}
		if t, ok := notificationTarget(n); ok && a.cfg.Patrol {
			bad, judged, err := a.flagged(ctx, t.kind, t.id.String())
			if err != nil {
				return err
			}
			if !judged {
				continue // answered once it has a verdict
			}
			if bad {
				a.cfg.Logf("reply skipped (flagged): notification %s", id)
				if err := a.store.PutHandled(ctx, id, "skip: flagged", dryRun, now); err != nil {
					return err
				}
				continue
			}
		}
		if a.cfg.Post {
			total, err := a.store.CountSince(ctx, kindThreadReply, now.Add(-capWindow))
			if err != nil {
				return err
			}
			chimes, err := a.store.CountChimesSince(ctx, now.Add(-capWindow), false)
			if err != nil {
				return err
			}
			total -= chimes // chime-ins have their own cap
			if total >= a.cfg.MaxRepliesPerDay {
				a.cfg.Logf("reply cap reached (%d/%d), leaving the rest for later", total, a.cfg.MaxRepliesPerDay)
				return nil
			}
			toUser, err := a.store.CountRepliesTo(ctx, kindThreadReply, n.Actor.Id.String(), now.Add(-capWindow))
			if err != nil {
				return err
			}
			if toUser >= repliesToUserPerDay {
				if err := a.store.PutHandled(ctx, id, "skip: per-user cap", dryRun, now); err != nil {
					return err
				}
				continue
			}
		}

		done, err := a.reply(ctx, now, n)
		var se *eventer.StatusError
		if errors.As(err, &se) && se.Status >= 400 && se.Status < 500 {
			// A client error about this one notification must not block the ones behind it.
			a.cfg.Logf("reply skipped (%v): notification %s", err, id)
			if err := a.store.PutHandled(ctx, id, "skip: "+se.Op+" "+http.StatusText(se.Status), dryRun, now); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !done {
			return nil // refused by the server; try again next tick
		}
		replied++
	}
	return nil
}

// skipReason applies the code-side rules for answering a notification.
func (a *Agent) skipReason(n api.UserNotification, now time.Time) string {
	switch {
	case now.Sub(n.CreatedAt) > replyWindow:
		return "stale"
	case n.Actor == nil:
		return "withdrawn user"
	case n.Actor.IsBot:
		return "bot"
	case n.Kind == api.THREADREPLY && addressedElsewhere(n.Content, a.me):
		return "addressed to someone else"
	}
	return triage(n.Content)
}

// languageOf is the language to answer content in. The bot's own name is dropped first: it is Japanese,
// and may be written without a space after it.
func (a *Agent) languageOf(content string) lang.Lang {
	if a.me != "" {
		content = strings.ReplaceAll(content, a.me, " ")
	}
	return lang.Detect(content)
}

// generateReply drafts a reply in l, which may quote names from what it answers.
func (a *Agent) generateReply(ctx context.Context, msgs []llm.Message, l lang.Lang, eventTitle string, target persona.Turn) (string, error) {
	names := strings.Join([]string{eventTitle, target.Speaker, target.Content, a.where.EventTitle, a.me}, "\n")
	return a.generateValid(ctx, msgs, func(text string) error {
		return check.Reply(text, persona.ReplyRunes(l), l, names)
	})
}

// reply drafts and (unless dry run) posts one reply. done is false when the server refused it.
func (a *Agent) reply(ctx context.Context, now time.Time, n api.UserNotification) (done bool, err error) {
	id := n.Id.String()
	dryRun := !a.cfg.Post
	l := a.languageOf(n.Content)
	msgs, err := a.replyPrompt(ctx, now, n, l)
	if err != nil {
		return false, err
	}
	text, err := a.generateReply(ctx, msgs, l, n.EventTitle, persona.Turn{Speaker: n.Actor.DisplayName, Content: n.Content})
	if errors.Is(err, errNoValidDraft) {
		a.cfg.Logf("reply skipped (no valid draft): notification %s", id)
		return true, a.store.PutHandled(ctx, id, "skip: no valid draft", dryRun, now)
	}
	if err != nil {
		return false, err // LLM unreachable: retry next tick
	}
	content := mentionPrefix(n.Actor.DisplayName) + text

	action := store.Action{
		Kind: kindThreadReply, EventID: n.EventId.String(), EventTitle: n.EventTitle, TargetUser: n.Actor.Id.String(),
		UserSaid: n.Content, Content: content, DryRun: dryRun, At: now,
	}
	if a.cfg.Post {
		// Recorded first: if the post lands but the response or the log write is lost, the bot misses
		// one reply instead of answering the same post twice.
		if err := a.store.PutHandled(ctx, id, "posting", dryRun, now); err != nil {
			return false, err
		}
		r, err := a.api.PostReply(ctx, n.ThreadId, content)
		var se *eventer.StatusError
		if errors.As(err, &se) {
			switch se.Status {
			case http.StatusTooManyRequests:
				// Either the 24h cap or the per-conversation streak; this conversation is left as is.
				a.cfg.Logf("server refused reply (429): %s", se.Body)
				return false, a.store.PutHandled(ctx, id, "refused: 429", dryRun, now)
			case http.StatusForbidden:
				a.pauseAfterForbidden(now, "reply", se)
				return false, a.store.PutHandled(ctx, id, "refused: 403", dryRun, now)
			case http.StatusNotFound:
				return true, a.store.PutHandled(ctx, id, "skip: thread deleted", dryRun, now)
			}
		}
		if err != nil {
			return false, err
		}
		action.ThreadID = r.Id.String()
		a.cfg.Logf("replied in thread %s to %q: %s", n.ThreadId, n.Actor.DisplayName, content)
	} else {
		a.cfg.Logf("[dry-run] reply in thread %s to %q: %s", n.ThreadId, n.Actor.DisplayName, content)
	}
	if err := a.store.Record(ctx, action); err != nil {
		return false, err
	}
	return true, a.store.PutHandled(ctx, id, "replied", dryRun, now)
}

// replyPrompt gathers the thread's opening post and the replies before the one being answered.
func (a *Agent) replyPrompt(ctx context.Context, now time.Time, n api.UserNotification, l lang.Lang) ([]llm.Message, error) {
	target := persona.Turn{Speaker: n.Actor.DisplayName, Content: n.Content}
	today := now.In(a.cfg.Location)
	var rel persona.Relation
	var err error
	user := n.Actor.Id.String()
	if rel.Notes, err = a.store.UserNotes(ctx, user); err != nil {
		return nil, err
	}
	if rel.Past, err = a.store.ExchangesWith(ctx, kindThreadReply, user, exchangesInPrompt); err != nil {
		return nil, err
	}
	if n.ReplyId == nil {
		return persona.ReplyMessages(today, l, n.EventTitle, nil, nil, target, rel, a.where), nil // mentioned in a thread's opening post
	}

	opening := persona.Turn{Content: unreadable}
	threads, err := a.api.Threads(ctx, n.EventId, 50)
	if err != nil {
		return nil, err
	}
	for _, t := range threads {
		if t.Id == n.ThreadId {
			opening = persona.Turn{Mine: t.IsMine, Content: screened(t.Content, t.IsMine)}
			if t.Author != nil {
				opening.Speaker = t.Author.DisplayName
			}
		}
	}

	replies, err := a.api.Replies(ctx, n.ThreadId, repliesToRead)
	if err != nil {
		return nil, err
	}
	end := 0 // target outside the first page: its context is unknown, so no history
	for i, r := range replies {
		if r.Id == *n.ReplyId {
			end = i
		}
	}
	var history []persona.Turn
	for _, r := range replies[max(0, end-historyInPrompt):end] {
		t := persona.Turn{Mine: r.IsMine, Content: screened(r.Content, r.IsMine)}
		if r.Author != nil {
			t.Speaker = r.Author.DisplayName
		}
		history = append(history, t)
	}
	return persona.ReplyMessages(today, l, n.EventTitle, &opening, history, target, rel, a.where), nil
}

const (
	unreadable = "（読み込めなかった）"
	withheld   = "（省略）"
)

// screened withholds other users' posts that the bot would not answer, so a third party's phone number
// or injected instructions in the thread never reach the LLM. The bot's own posts are kept.
func screened(content string, mine bool) string {
	if !mine && triage(content) != "" {
		return withheld
	}
	return content
}

// summarizeNotes turns each user's exchanges from past months into one note per month, then condenses
// a user's month notes into their year note once there are monthsPerYearNote of them, and deletes the
// notes on users not replied to for noteRetention (the bot cannot see withdrawals). It runs at the
// first upkeep of a month, or later if the bot was off then. A user whose note cannot be written is
// skipped and retried at the next upkeep; their words are kept until it is.
func (a *Agent) summarizeNotes(ctx context.Context, now time.Time) error {
	local := now.In(a.cfg.Location)
	thisMonth := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, a.cfg.Location)
	exchanges, err := a.store.ExchangesBefore(ctx, kindThreadReply, thisMonth)
	if err != nil {
		return err
	}
	type key struct{ user, month string }
	var order []key
	groups := map[key][]store.Exchange{}
	for _, e := range exchanges {
		k := key{e.User, e.At.In(a.cfg.Location).Format("2006-01")}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], e)
	}
	for _, k := range order {
		start, err := time.ParseInLocation("2006-01", k.month, a.cfg.Location)
		if err != nil {
			return err
		}
		text, err := a.generate(ctx, persona.MonthNoteMessages(local, k.month, groups[k]), persona.MaxNoteRunes)
		if err != nil {
			a.cfg.Logf("note %s on user %s skipped: %v", k.month, k.user, err)
			continue
		}
		if err := a.store.PutMonthNote(ctx, kindThreadReply, k.user, k.month, text, start, start.AddDate(0, 1, 0), now); err != nil {
			return err
		}
		a.cfg.Logf("note %s on user %s: %s", k.month, k.user, text)
	}

	users, err := a.store.UsersWithMonthNotes(ctx, monthsPerYearNote)
	if err != nil {
		return err
	}
	for _, u := range users {
		notes, err := a.store.UserNotes(ctx, u)
		if err != nil {
			return err
		}
		text, err := a.generate(ctx, persona.YearNoteMessages(local, notes), persona.MaxNoteRunes)
		if err != nil {
			a.cfg.Logf("year note on user %s skipped: %v", u, err)
			continue
		}
		if err := a.store.CondenseNotes(ctx, u, text, now); err != nil {
			return err
		}
		a.cfg.Logf("year note on user %s: %s", u, text)
	}

	n, err := a.store.ForgetQuietUsers(ctx, kindThreadReply, now.Add(-noteRetention))
	if err != nil {
		return err
	}
	if n > 0 {
		a.cfg.Logf("deleted %d notes on users not talked to for a year", n)
	}
	return nil
}
