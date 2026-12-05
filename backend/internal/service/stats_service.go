package service

import (
	"context"
)

type StatsService struct {
	repo Store
}

func NewStatsService(repo Store) *StatsService {
	return &StatsService{
		repo: repo,
	}
}

func (s *StatsService) IncrementDailyVisit(ctx context.Context) (int32, error) {
	return s.repo.IncrementDailyVisit(ctx)
}

func (s *StatsService) GetDailyVisit(ctx context.Context) (int32, error) {
	return s.repo.GetDailyVisit(ctx)
}
