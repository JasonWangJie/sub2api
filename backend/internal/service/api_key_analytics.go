package service

import (
	"context"
	"fmt"
	"time"
)

type APIKeyAnalyticsFilters struct {
	Search    string
	GroupID   *int64
	Status    string
	StartTime time.Time
	EndTime   time.Time // Exclusive upper bound.
}

type APIKeyAnalyticsRow struct {
	APIKeyID     int64   `json:"api_key_id"`
	Name         string  `json:"name"`
	GroupID      *int64  `json:"group_id"`
	GroupName    string  `json:"group_name"`
	ActualCost   float64 `json:"actual_cost"`
	TotalTokens  int64   `json:"total_tokens,string"` // Preserve integer precision in browser clients.
	RequestCount int64   `json:"request_count"`
}

type APIKeyAnalytics struct {
	Items        []APIKeyAnalyticsRow `json:"items"`
	RetainedFrom *time.Time           `json:"retained_from"`
	Coverage     string               `json:"coverage"`
}

type apiKeyAnalyticsRepository interface {
	GetAPIKeyAnalytics(ctx context.Context, userID int64, filters APIKeyAnalyticsFilters) (*APIKeyAnalytics, error)
}

func (s *UsageService) GetAPIKeyAnalytics(ctx context.Context, userID int64, filters APIKeyAnalyticsFilters) (*APIKeyAnalytics, error) {
	repo, ok := s.usageRepo.(apiKeyAnalyticsRepository)
	if !ok {
		return nil, fmt.Errorf("API key analytics repository unavailable")
	}
	result, err := repo.GetAPIKeyAnalytics(ctx, userID, filters)
	if err != nil {
		return nil, fmt.Errorf("get API key analytics: %w", err)
	}
	return result, nil
}
