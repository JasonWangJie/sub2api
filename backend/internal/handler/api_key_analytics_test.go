package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type apiKeyAnalyticsRepoStub struct {
	service.UsageLogRepository
	userID  int64
	filters service.APIKeyAnalyticsFilters
}

func (r *apiKeyAnalyticsRepoStub) GetAPIKeyAnalytics(_ context.Context, userID int64, filters service.APIKeyAnalyticsFilters) (*service.APIKeyAnalytics, error) {
	r.userID = userID
	r.filters = filters
	return &service.APIKeyAnalytics{
		Items:    []service.APIKeyAnalyticsRow{{APIKeyID: 4, Name: "项目", TotalTokens: 9007199254740993}},
		Coverage: "available",
	}, nil
}

func TestAPIKeyAnalyticsUsesSessionSubject(t *testing.T) {
	repo := &apiKeyAnalyticsRepoStub{}
	handler := &UsageHandler{usageService: service.NewUsageService(repo, nil, nil, nil)}
	router := gin.New()
	router.GET("/usage/api-key-analytics", func(c *gin.Context) {
		if c.GetHeader("test-session") == "owner" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 12})
		}
		handler.APIKeyAnalytics(c)
	})

	const path = "/usage/api-key-analytics?user_id=91&api_key_id=100&group_id=0&status=inactive&search=tea&start_date=2024-03-10&end_date=2024-03-10&timezone=America%2FNew_York"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Zero(t, repo.userID)

	w = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("test-session", "owner")
	router.ServeHTTP(w, request)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, int64(12), repo.userID)
	require.Equal(t, "tea", repo.filters.Search)
	require.Equal(t, "inactive", repo.filters.Status)
	require.Equal(t, int64(0), *repo.filters.GroupID)
	require.Equal(t, 23*time.Hour, repo.filters.EndTime.Sub(repo.filters.StartTime))
	require.Contains(t, w.Body.String(), "\"total_tokens\":\"9007199254740993\"")
}

func TestAPIKeyAnalyticsDateValidation(t *testing.T) {
	for _, params := range []string{
		"start_date=2025-02-29&end_date=2025-03-01",
		"start_date=2024-03-01&end_date=2024-02-29",
		"start_date=2024-02-29&end_date=2024-02-29&group_id=-1",
		"start_date=2024-02-29&end_date=2024-02-29&status=invalid",
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+params, nil)
		_, err := parseAPIKeyAnalyticsFilters(c)
		require.Error(t, err, params)
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/?start_date=2024-09-08&end_date=2024-09-08&timezone=America%2FSantiago", nil)
	filters, err := parseAPIKeyAnalyticsFilters(c)
	require.NoError(t, err)
	require.Equal(t, "2024-09-08 01:00", filters.StartTime.Format("2006-01-02 15:04"))
	require.Equal(t, "2024-09-09 00:00", filters.EndTime.Format("2006-01-02 15:04"))
}
