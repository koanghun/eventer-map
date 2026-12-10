// Command bot runs イベマちゃん, the Eventer Map mascot, while this PC is on.
//
// Credentials come from the environment only: EVENTER_BOT_EMAIL, EVENTER_BOT_PASSWORD.
// Without --post it is a dry run: drafts are generated and logged but never published.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eventer-map-bot/internal/agent"
	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/store"
)

func main() {
	apiURL := flag.String("api", os.Getenv("EVENTER_API_URL"), "Eventer Map API base URL (env EVENTER_API_URL)")
	llmURL := flag.String("llm", envOr("BOT_LLM_URL", "http://127.0.0.1:8080/v1"), "OpenAI-compatible endpoint (env BOT_LLM_URL)")
	llmModel := flag.String("model", os.Getenv("BOT_LLM_MODEL"), "model name for hosted endpoints (env BOT_LLM_MODEL)")
	dbPath := flag.String("db", envOr("BOT_DB", "bot.db"), "SQLite action log path (env BOT_DB)")
	post := flag.Bool("post", false, "publish posts (default: dry run)")
	once := flag.Bool("once", false, "run one cycle and exit")
	interval := flag.Duration("interval", 30*time.Minute, "time between cycles")
	maxPerDay := flag.Int("max-per-day", 3, "max real posts per rolling 24h")
	lookAhead := flag.Duration("look-ahead", 30*24*time.Hour, "how far ahead to look for events")
	flag.Parse()

	if *apiURL == "" {
		log.Fatal("EVENTER_API_URL (or -api) is required")
	}
	email, password := os.Getenv("EVENTER_BOT_EMAIL"), os.Getenv("EVENTER_BOT_PASSWORD")
	if *post && (email == "" || password == "") {
		log.Fatal("--post requires EVENTER_BOT_EMAIL and EVENTER_BOT_PASSWORD")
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
	}, apiClient, llm.New(*llmURL, *llmModel, os.Getenv("BOT_LLM_API_KEY")), st)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mode := "dry-run"
	if *post {
		mode = "POST"
	}
	log.Printf("イベマちゃん started (%s, interval %s)", mode, *interval)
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
