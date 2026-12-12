// Command bot runs イベマちゃん, the Eventer Map mascot, while this PC is on.
//
// Credentials come from the environment only: EVENTER_BOT_EMAIL, EVENTER_BOT_PASSWORD.
// A .env file in the working directory is read first; variables already set in the shell win.
// Without --post it is a dry run: drafts are generated and logged but never published.
// Flagged posts are only logged unless both --post and --report are given.
// Answering replies and mentions reads the bot's notifications, so it needs the credentials even in a dry run.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode"

	"eventer-map-bot/internal/agent"
	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/source"
	"eventer-map-bot/internal/store"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}
	apiURL := flag.String("api", os.Getenv("EVENTER_API_URL"), "Eventer Map API base URL (env EVENTER_API_URL)")
	llmURL := flag.String("llm", envOr("BOT_LLM_URL", "http://127.0.0.1:8080/v1"), "OpenAI-compatible endpoint (env BOT_LLM_URL)")
	llmModel := flag.String("model", os.Getenv("BOT_LLM_MODEL"), "model name for hosted endpoints (env BOT_LLM_MODEL)")
	dbPath := flag.String("db", envOr("BOT_DB", "bot.db"), "SQLite action log path (env BOT_DB)")
	post := flag.Bool("post", false, "publish posts (default: dry run)")
	once := flag.Bool("once", false, "run one cycle and exit")
	interval := flag.Duration("interval", 30*time.Minute, "time between cycles")
	maxPerDay := flag.Int("max-per-day", 20, "max real posts per rolling 24h; above 20 (the server cap) is lowered to 20")
	maxRepliesPerDay := flag.Int("max-replies-per-day", 100, "max real replies to users per rolling 24h; 0 turns replies off, above 100 (the server cap) is lowered to 100")
	lookAhead := flag.Duration("look-ahead", 30*24*time.Hour, "how far ahead to look for events")
	sourcesPath := flag.String("sources", os.Getenv("BOT_SOURCES"), "JSON list of pages to propose events from (env BOT_SOURCES); empty disables proposals. List each page by its final URL: redirects to another scheme or host are refused")
	patrol := flag.Bool("patrol", true, "judge other users' posts the bot reads, and skip the ones it flags")
	report := flag.Bool("report", false, "with --post, report flagged posts and call for the admins in a reply (default: only log them)")
	listProposals := flag.Bool("proposals", false, "print upcoming event proposals and exit")
	flag.Parse()

	if *listProposals {
		if err := printProposals(*dbPath); err != nil {
			log.Fatal(err)
		}
		return
	}

	if *apiURL == "" {
		log.Fatal("EVENTER_API_URL (or -api) is required")
	}
	email, password := os.Getenv("EVENTER_BOT_EMAIL"), os.Getenv("EVENTER_BOT_PASSWORD")
	if *post && (email == "" || password == "") {
		log.Fatal("--post requires EVENTER_BOT_EMAIL and EVENTER_BOT_PASSWORD")
	}

	if *report && !*post {
		log.Fatal("--report requires --post")
	}
	if *report && !*patrol {
		log.Fatal("--report requires --patrol")
	}

	var sources []source.Source
	if *sourcesPath != "" {
		var err error
		if sources, err = source.Load(*sourcesPath); err != nil {
			log.Fatal(err)
		}
	}

	apiClient, err := eventer.New(*apiURL, email, password)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	a := agent.New(agent.Config{
		Post:        *post,
		MaxPerDay:   *maxPerDay,
		LookAhead:   *lookAhead,
		Categories:  []api.EventCategory{api.LIVE, api.FESTIVAL},
		MaxAttempts: 3,
		Temperature: 1.0,

		MaxRepliesPerDay: *maxRepliesPerDay,

		Patrol: *patrol,
		Report: *report,

		Sources: sources,
	}, apiClient, llm.New(*llmURL, *llmModel, os.Getenv("BOT_LLM_API_KEY")), st)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mode := "dry-run"
	if *post {
		mode = "POST"
	}
	if *report {
		mode += ", REPORT"
	}
	log.Printf("イベマちゃん started (%s, interval %s, %d source(s))", mode, *interval, len(sources))
	for {
		if err := a.Tick(ctx); err != nil {
			log.Printf("cycle failed: %v", err)
		}
		if *once {
			return
		}
		select {
		case <-ctx.Done():
			log.Print("stopped")
			return
		case <-time.After(*interval):
		}
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// printProposals lists events found on source pages, for a person to check and register.
func printProposals(dbPath string) error {
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	ps, err := st.Proposals(context.Background(), time.Now().Format("2006-01-02"))
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		fmt.Println("no upcoming proposals")
		return nil
	}
	for _, p := range ps {
		fmt.Printf("%s  %s\n  会場: %s (%s)  カテゴリ: %s\n", p.Date, printable(p.Title), printable(p.Venue), p.VenueID, p.Category)
		if p.Open != "" || p.Start != "" {
			fmt.Printf("  OPEN %s / START %s\n", orDash(p.Open), orDash(p.Start))
		}
		if len(p.Artists) > 0 {
			fmt.Printf("  出演: %s\n", printable(strings.Join(p.Artists, ", ")))
		}
		fmt.Printf("  出典: %s\n\n", printable(p.SourceURL))
	}
	return nil
}

// printable drops control characters (e.g. terminal escape sequences) from text taken off web pages.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
