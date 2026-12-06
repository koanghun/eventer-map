package service

import (
	"context"
	"errors"
	"testing"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

func TestBotUserEarnsNoPoints(t *testing.T) {
	var calls []pointCall
	db := newPointStubDB(&calls, &stubTxState{}, nil)
	defer db.Close()

	if err := awardPoints(context.Background(), repository.New(db), BotUserID, PointCreateEvent, uuid.New()); err != nil {
		t.Fatalf("awardPoints: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("expected no point calls for the bot, got %+v", calls)
	}
}

func TestBotUserIsHiddenFromFollowAndBlock(t *testing.T) {
	// A nil repository proves the bot is rejected before any DB access.
	s := NewUserService(nil)
	ctx := context.Background()

	if err := s.FollowUser(ctx, uuid.New(), BotUserID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FollowUser(bot) = %v, want ErrNotFound", err)
	}
	if err := s.BlockUser(ctx, uuid.New(), BotUserID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("BlockUser(bot) = %v, want ErrNotFound", err)
	}
}
