//go:build unit

package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestScheduledCandyPresetMatchesManual(t *testing.T) {
	ui := filepath.Join("..", "..", "..", "frontend", "src")
	modal, err := os.ReadFile(filepath.Join(ui, "components", "admin", "account", "AccountReasoningTestModal.vue"))
	require.NoError(t, err)
	for _, locale := range []string{"zh", "en"} {
		t.Run(locale, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(ui, "i18n", "locales", locale, "admin", "accounts.ts"))
			require.NoError(t, err)
			label := func(key string) string {
				match := regexp.MustCompile(`(?m)^\s*` + key + `: '([^']*)'`).FindSubmatch(source)
				require.Len(t, match, 2, key)
				return string(match[1])
			}
			row := func(key string) string {
				match := regexp.MustCompile(`shape: '` + key + `', counts: \[([0-9, ]+)\]`).FindSubmatch(modal)
				require.Len(t, match, 2)
				return "| " + label(key) + " | " + strings.ReplaceAll(string(match[1]), ", ", " | ") + " |"
			}
			want := strings.Join([]string{
				label("candySetup"), "",
				"| " + strings.Join([]string{label("shape"), label("apple"), label("peach"), label("watermelon")}, " | ") + " |",
				"| --- | --- | --- | --- |", row("round"), row("star"), "",
				label("candyQuestion"), label("candyPairs"),
			}, "\n")
			require.Equal(t, want, scheduledCandyPrompts[locale])
		})
	}
}

func TestScheduledCandyUsesMappedModelAndSingleAttempt(t *testing.T) {
	const complete = `{"type":"response.completed","response":{"status":"completed"}}`
	for _, tc := range []struct {
		name, locale, want, why string
		httpStatus              int
		events                  []string
	}{
		{"split literal", "zh", ReasoningTestPassed, "", 200, []string{`{"type":"response.output_text.delta","delta":"2"}`, `{"type":"response.output_text.delta","delta":"1"}`, complete}},
		{"literal in 210", "en", ReasoningTestPassed, "", 200, []string{`{"type":"response.output_text.delta","delta":"210"}`, complete}},
		{"literal absent", "zh", ReasoningTestFailed, "missing_literal", 200, []string{`{"type":"response.output_text.delta","delta":"20"}`, complete}},
		{"without completion", "en", ReasoningTestInconclusive, "incomplete", 200, []string{`{"type":"response.output_text.delta","delta":"21"}`}},
		{"tool after answer", "en", ReasoningTestInconclusive, "tool_call", 200, []string{`{"type":"response.output_text.delta","delta":"21"}`, `{"type":"response.output_item.done","item":{"type":"function_call","arguments":"21"}}`, complete}},
		{"structured refusal", "zh", ReasoningTestInconclusive, "refusal", 200, []string{`{"type":"response.refusal.delta","delta":"21"}`, complete}},
		{"plain refusal", "en", ReasoningTestInconclusive, "refusal", 200, []string{`{"type":"response.output_text.delta","delta":"Sorry, I cannot answer question 21."}`, complete}},
		{"plain Chinese refusal", "zh", ReasoningTestInconclusive, "refusal", 200, []string{`{"type":"response.output_text.delta","delta":"抱歉，作为语言模型，我无法回答这个问题。"}`, complete}},
		{"reasoning alone", "en", ReasoningTestInconclusive, "empty_answer", 200, []string{`{"type":"response.reasoning_summary_text.delta","delta":"21"}`, complete}},
		{"reasoning with final answer", "en", ReasoningTestFailed, "missing_literal", 200, []string{`{"type":"response.output_text.delta","delta":"<think>21</think>20"}`, complete}},
		{"commentary text excluded", "en", ReasoningTestFailed, "missing_literal", 200, []string{`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","phase":"commentary"}}`, `{"type":"response.output_text.delta","output_index":0,"delta":"21"}`, `{"type":"response.output_text.delta","output_index":1,"delta":"20"}`, complete}},
		{"401", "zh", ReasoningTestInconclusive, "http_401", 401, nil},
		{"429", "zh", ReasoningTestInconclusive, "http_429", 429, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, ReasoningTestPaused: true,
				Credentials: map[string]any{"api_key": "fake", "model_mapping": map[string]any{"selected-model": "gpt-5.4"}}}
			var reply strings.Builder
			for _, event := range tc.events {
				reply.WriteString("data: " + event + "\n\n")
			}
			svc, upstream := adaptiveCNAccountTestService(account, newJSONResponse(tc.httpStatus, reply.String()))
			run := &ScheduledReasoningTestRun{AccountID: account.ID, ModelID: "selected-model", Locale: tc.locale, ReasoningEffort: "high"}
			svc.runScheduledCandyTest(context.Background(), run)
			require.Len(t, upstream.requests, 1)
			require.True(t, AccountTestSingleAttempt(upstream.lastReq.Context()))
			require.True(t, HTTPUpstreamRedirectsDisabled(upstream.lastReq.Context()))
			require.Equal(t, "gpt-5.4", run.UpstreamModel)
			require.Equal(t, "gpt-5.4", gjson.GetBytes(upstream.lastBody, "model").String())
			require.Equal(t, "high", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
			require.Equal(t, scheduledCandyPrompts[tc.locale], gjson.GetBytes(upstream.lastBody, "input.0.content.0.text").String())
			require.Equal(t, tc.want, run.Status)
			require.Equal(t, tc.why, run.Reason)
			require.Equal(t, StatusActive, account.Status)
			require.Nil(t, account.RateLimitResetAt)
		})
	}
}

func TestScheduledCandyDoesNotRefreshOrRetryAntigravity(t *testing.T) {
	account := &Account{ID: 10, Platform: PlatformAntigravity, Type: AccountTypeOAuth,
		Credentials: map[string]any{"access_token": "fake", "project_id": "fake-project", "model_mapping": map[string]any{"gemini-3.5-flash": "gemini-3.5-flash"}}}
	svc, upstream := adaptiveCNAccountTestService(account, newJSONResponse(http.StatusServiceUnavailable, "unavailable"))
	svc.antigravityGatewayService = newAntigravityCompatService(config.GatewayConfig{}, upstream)
	run := &ScheduledReasoningTestRun{AccountID: account.ID, ModelID: "gemini-3.5-flash", Locale: "zh", ReasoningEffort: "medium"}
	svc.runScheduledCandyTest(context.Background(), run)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, ReasoningTestInconclusive, run.Status)
	require.Equal(t, "http_503", run.Reason)
	reader, err := gzip.NewReader(bytes.NewReader(upstream.lastBody))
	require.NoError(t, err)
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.Equal(t, "medium", gjson.GetBytes(body, "request.generationConfig.thinkingConfig.thinkingLevel").String())

	run.ReasoningEffort = "xhigh"
	svc.runScheduledCandyTest(context.Background(), run)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "model_or_effort_unavailable", run.Reason)
}

func TestScheduledCandyTransportErrorStaysInconclusive(t *testing.T) {
	account := &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Schedulable: true,
		Status: StatusActive, Credentials: map[string]any{"api_key": "fake"}}
	svc, upstream := adaptiveCNAccountTestService(account)
	upstream.err = io.ErrUnexpectedEOF
	run := &ScheduledReasoningTestRun{AccountID: account.ID, ModelID: "gpt-5.4", Locale: "en", ReasoningEffort: "high"}
	svc.runScheduledCandyTest(context.Background(), run)
	require.Equal(t, ReasoningTestInconclusive, run.Status)
	require.Equal(t, "upstream_error", run.Reason)
	require.Len(t, upstream.requests, 1)
	require.True(t, account.IsSchedulable())
}

func TestScheduledCandyStreamRequiresFinalAnswerAcrossProtocols(t *testing.T) {
	for _, tc := range []struct {
		protocol, stream, status, reason string
	}{
		{"chat", `{"choices":[{"delta":{"reasoning_content":"21","content":"20"},"finish_reason":"stop"}]}`, ReasoningTestFailed, "missing_literal"},
		{"chat", `{"choices":[{"delta":{"content":"21","tool_calls":[{"function":{"arguments":"21"}}]},"finish_reason":"stop"}]}`, ReasoningTestInconclusive, "tool_call"},
		{"chat", `{"choices":[{"delta":{"content":"21"}}]}`, ReasoningTestInconclusive, "incomplete"},
		{"gemini", `{"candidates":[{"content":{"parts":[{"thought":true,"text":"21"},{"text":"20"}]},"finishReason":"STOP"}]}`, ReasoningTestFailed, "missing_literal"},
		{"gemini", `{"candidates":[{"content":{"parts":[{"text":"21"}]},"finishReason":"SAFETY"}]}`, ReasoningTestInconclusive, "refusal"},
		{"claude", `{"type":"content_block_delta","delta":{"type":"text_delta","text":"21"}}
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}
data: {"type":"message_stop"}`, ReasoningTestPassed, ""},
		{"claude", `{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"21"}}
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}
data: {"type":"message_stop"}`, ReasoningTestInconclusive, "empty_answer"},
	} {
		t.Run(tc.protocol+"/"+tc.reason, func(t *testing.T) {
			run := &ScheduledReasoningTestRun{}
			classifyCandyStream(run, strings.NewReader("data: "+tc.stream+"\ndata: [DONE]\n"), tc.protocol)
			require.Equal(t, tc.status, run.Status)
			require.Equal(t, tc.reason, run.Reason)
		})
	}
}

type scheduledReasoningMailRepoStub struct {
	ScheduledReasoningTestRepository
}

func (scheduledReasoningMailRepoStub) IsCurrent(context.Context, *ScheduledReasoningTestRun) (bool, error) {
	return true, nil
}

type scheduledReasoningUsersStub struct {
	UserRepository
	t *testing.T
}

func (s scheduledReasoningUsersStub) ListWithFilters(_ context.Context, p pagination.PaginationParams, f UserListFilters) ([]User, *pagination.PaginationResult, error) {
	require.Equal(s.t, RoleAdmin, f.Role)
	require.Equal(s.t, StatusActive, f.Status)
	require.False(s.t, f.IncludeDeleted)
	if p.Page == 1 {
		return []User{{Email: "owner@example.test"}, {Email: "admin@example.test"}}, &pagination.PaginationResult{Total: 101}, nil
	}
	return []User{{Email: "ops@example.test"}}, &pagination.PaginationResult{Total: 101}, nil
}

func TestScheduledCandyEmailsActiveAdminsAndReportsSMTPFailure(t *testing.T) {
	ctx := context.Background()
	mailSettings := newNotificationEmailMemorySettingRepo()
	smtp := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, mailSettings.SetMultiple(ctx, smtp.settings()))
	svc := &ScheduledReasoningTestService{
		repo:  scheduledReasoningMailRepoStub{},
		users: scheduledReasoningUsersStub{t: t},
		email: NewEmailService(mailSettings, nil),
	}
	account := &Account{ID: 7, Name: "<account>"}
	run := &ScheduledReasoningTestRun{ModelID: "gpt-5.4", ReasoningEffort: "high"}
	state, sent, failed := svc.sendFailureEmails(ctx, account, run)
	require.Equal(t, "sent", state)
	require.Equal(t, 3, sent)
	require.Zero(t, failed)
	require.Equal(t, int64(3), smtp.messageCount())
	require.Contains(t, smtp.lastMessageBody(t), "&lt;account&gt;")

	svc.email = NewEmailService(newNotificationEmailMemorySettingRepo(), nil)
	state, sent, failed = svc.sendFailureEmails(ctx, account, run)
	require.Equal(t, "failed", state)
	require.Zero(t, sent)
	require.Equal(t, 3, failed)
}
