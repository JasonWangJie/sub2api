package admin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type reasoningTestAccountRepo struct {
	service.AccountRepository
	account *service.Account
}

func (r reasoningTestAccountRepo) GetByID(_ context.Context, id int64) (*service.Account, error) {
	if id != r.account.ID {
		return nil, errors.New("account not found")
	}
	return r.account, nil
}

func TestAccountHandlerReasoningUsesExistingTestRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &service.Account{
		ID: 19, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url": "https://relay.example", "api_key": "local-test-key",
			"model_mapping": map[string]any{"public-text": "gpt-5.4"},
		},
	}
	upstream := &syncUpstreamHTTPUpstream{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"output_text\":\"21\"}}\n\n")),
	}}
	handler := &AccountHandler{
		accountTestService: service.NewAccountTestService(
			reasoningTestAccountRepo{account: account}, nil, nil, nil, nil, upstream, &config.Config{}, nil,
		),
		// Reasoning success must not invoke account recovery.
		rateLimitService: &service.RateLimitService{},
	}
	router := gin.New()
	router.POST("/api/v1/admin/accounts/:id/test", handler.Test)
	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"mode":"reasoning","model_id":"public-text","prompt":"Return a number","reasoning_effort":"high"}`)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/19/test", body)
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, request)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Body.String(), `"type":"content","text":"21"`)
	require.Contains(t, rec.Body.String(), `"type":"test_complete","success":true`)
	require.Len(t, upstream.requests, 1)
	outbound, err := io.ReadAll(upstream.requests[0].Body)
	require.NoError(t, err)
	require.Equal(t, "gpt-5.4", gjson.GetBytes(outbound, "model").String())
	require.Equal(t, "Return a number", gjson.GetBytes(outbound, "input.0.content.0.text").String())
	require.Equal(t, "high", gjson.GetBytes(outbound, "reasoning.effort").String())
}
