//go:build unit

package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAccountReasoningSendsQuestionAndEffortToSelectedAccount(t *testing.T) {
	const question = "糖果题\n最少取几颗？"
	const responsesPath = "input.0.content.0.text"
	const chatPath = "messages.0.content"
	const claudePath = "messages.0.content.0.text"
	const geminiPath = "contents.0.parts.0.text"
	const responsesSSE = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"21 颗\"}\n" +
		"data: {\"type\":\"response.completed\"}\n"
	const chatSSE = "data: {\"choices\":[{\"delta\":{\"content\":\"21 颗\"},\"finish_reason\":\"stop\"}]}\n" +
		"data: [DONE]\n"
	const claudeSSE = "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"21 颗\"}}\n" +
		"data: {\"type\":\"message_stop\"}\n"
	const geminiSSE = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"thought\":true,\"text\":\"omit thoughts\"},{\"text\":\"21 颗\"}]},\"finishReason\":\"STOP\"}]}"
	const antigravitySSE = "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"21 颗\"}]},\"finishReason\":\"STOP\"}]}}\n"

	for _, tt := range []struct {
		name, platform, accountType, protocol, model, baseURL     string
		path, promptField, effort, effortField, wireEffort, reply string
	}{
		{"Codex OAuth", PlatformOpenAI, AccountTypeOAuth, "", "gpt-5.6-sol", "", "/backend-api/codex/responses", responsesPath, "xhigh", "reasoning.effort", "xhigh", responsesSSE},
		{"OpenAI Responses", PlatformOpenAI, AccountTypeAPIKey, "", "gpt-5.4", "https://relay.example/v1", "/v1/responses", responsesPath, "high", "reasoning.effort", "high", responsesSSE},
		{"OpenAI Chat", PlatformOpenAI, AccountTypeAPIKey, APIProtocolChatCompletions, "gpt-5.4", "https://relay.example/v1", "/v1/chat/completions", chatPath, "low", "reasoning_effort", "low", chatSSE},
		{"Claude API", PlatformAnthropic, AccountTypeAPIKey, "", "claude-sonnet-4-6", "", "/v1/messages", "messages.0.content", "max", "output_config.effort", "max", claudeSSE},
		{"Claude relay", PlatformAnthropic, AccountTypeAPIKey, "", "claude-sonnet-4-6", "https://relay.example", "/v1/messages", claudePath, "high", "output_config.effort", "high", claudeSSE},
		{"Gemini level", PlatformGemini, AccountTypeAPIKey, "", "gemini-3.5-flash", "https://relay.example", "/v1beta/models/gemini-3.5-flash:streamGenerateContent", geminiPath, "medium", "generationConfig.thinkingConfig.thinkingLevel", "medium", geminiSSE},
		{"Gemini budget", PlatformGemini, AccountTypeAPIKey, "", "gemini-2.5-flash", "https://relay.example", "/v1beta/models/gemini-2.5-flash:streamGenerateContent", geminiPath, "low", "generationConfig.thinkingConfig.thinkingBudget", "1024", geminiSSE},
		{"Grok Responses", PlatformGrok, AccountTypeAPIKey, "", "grok-4.7", "", "/v1/responses", "input", "xhigh", "reasoning.effort", "xhigh", responsesSSE},
		{"DeepSeek adaptive", PlatformDeepseek, AccountTypeAPIKey, APIProtocolAdaptive, "deepseek-v4-pro", "", "/v1/chat/completions", chatPath, "max", "reasoning_effort", "max", chatSSE},
		{"DeepSeek pinned Responses", PlatformDeepseek, AccountTypeAPIKey, APIProtocolResponses, "deepseek-v4-pro", "https://relay.example", "/responses", responsesPath, "max", "reasoning.effort", "max", responsesSSE},
		{"GLM pinned Anthropic", PlatformZhipu, AccountTypeAPIKey, APIProtocolAnthropic, "glm-5.3", "https://relay.example", "/v1/messages", claudePath, "low", "output_config.effort", "low", claudeSSE},
		{"OpenCode model-routed Responses", PlatformOpenCodeGo, AccountTypeAPIKey, APIProtocolAdaptive, "gpt-5.4", "", "/zen/go/v1/responses", responsesPath, "medium", "reasoning.effort", "medium", responsesSSE},
		{"Ollama Cloud pinned Responses", PlatformOllamaCloud, AccountTypeAPIKey, APIProtocolResponses, "glm-5.3", "https://relay.example", "/v1/responses", responsesPath, "high", "reasoning.effort", "high", responsesSSE},
		{"Antigravity OAuth Gemini", PlatformAntigravity, AccountTypeOAuth, "", "gemini-3.5-flash", "", "/v1internal:streamGenerateContent", "request." + geminiPath, "medium", "request.generationConfig.thinkingConfig.thinkingLevel", "medium", antigravitySSE},
		{"Antigravity OAuth Claude", PlatformAntigravity, AccountTypeOAuth, "", "claude-sonnet-4-6", "", "/v1internal:streamGenerateContent", "request." + geminiPath, "low", "request.generationConfig.thinkingConfig.thinkingBudget", "1024", antigravitySSE},
		{"Bedrock", PlatformAnthropic, AccountTypeBedrock, "", "claude-sonnet-5-5", "", "/model/global.anthropic.claude-sonnet-5-5/invoke", claudePath, "high", "output_config.effort", "high", `{"content":[{"type":"thinking","thinking":"omit thoughts"},{"type":"text","text":"21 颗"}],"stop_reason":"end_turn"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := &Account{
				ID: 167, Platform: tt.platform, Type: tt.accountType, Status: StatusActive, Concurrency: 1,
				Credentials: map[string]any{
					"api_key": "test-key", "access_token": "test-token", "project_id": "test-project",
					"base_url": tt.baseURL, "api_protocol": tt.protocol, "auth_mode": "apikey",
					"model_mapping": map[string]any{"public-model": tt.model},
				},
			}
			if tt.protocol == APIProtocolAdaptive {
				account.Credentials["api_base_urls"] = map[string]any{
					APIProtocolChatCompletions: "https://chat.example/v1",
				}
			}
			if tt.platform == PlatformOpenAI && tt.protocol == APIProtocolChatCompletions {
				account.Extra = map[string]any{openai_compat.ExtraKeyResponsesSupported: false}
			}
			proxyID := int64(18)
			account.ProxyID = &proxyID
			account.Proxy = &Proxy{Protocol: "http", Host: "proxy.example", Port: 8080}
			svc, upstream := adaptiveCNAccountTestService(account, newJSONResponse(http.StatusOK, tt.reply))
			if tt.platform == PlatformAntigravity {
				svc.antigravityGatewayService = newAntigravityCompatService(config.GatewayConfig{}, upstream)
			}
			ctx, rec := newTestContext()
			err := svc.TestAccountConnection(ctx, account.ID, "public-model", question, AccountTestModeReasoning, AccountTestOptions{ReasoningEffort: tt.effort})
			require.NoError(t, err, rec.Body.String())
			require.Len(t, upstream.requests, 1)
			require.Equal(t, tt.path, upstream.lastReq.URL.Path)
			require.Equal(t, account.Proxy.URL(), upstream.lastProxyURL)
			body := upstream.lastBody
			if upstream.lastReq.Header.Get("Content-Encoding") == "gzip" {
				reader, err := gzip.NewReader(bytes.NewReader(body))
				require.NoError(t, err)
				body, err = io.ReadAll(reader)
				require.NoError(t, err)
				require.NoError(t, reader.Close())
			}
			if tt.platform != PlatformGemini && tt.accountType != AccountTypeBedrock {
				require.Equal(t, tt.model, gjson.GetBytes(body, "model").String())
			}
			require.Equal(t, question, gjson.GetBytes(body, tt.promptField).String())
			require.Equal(t, tt.wireEffort, gjson.GetBytes(body, tt.effortField).String())
			require.False(t, gjson.GetBytes(body, "tools").Exists())
			require.False(t, gjson.GetBytes(body, "request.tools").Exists())
			require.Contains(t, rec.Body.String(), "21 颗")
			require.NotContains(t, rec.Body.String(), "omit thoughts")
			require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"test_complete"`))
		})
	}
}

func TestAccountReasoningRejectedBeforeUpstream(t *testing.T) {
	for _, tt := range []struct {
		name, platform, mappedModel, prompt, effort string
	}{
		{"empty question", PlatformOpenAI, "gpt-5.4", " ", ""},
		{"mapped OpenAI image", PlatformOpenAI, "gpt-image-2", "test", ""},
		{"mapped Gemini image", PlatformGemini, "gemini-3.1-flash-image", "test", ""},
		{"mapped Grok video", PlatformGrok, "grok-imagine-video", "test", ""},
		{"System One", PlatformTypeSafe, "jev-latest", "test", ""},
		{"unsupported effort", PlatformAnthropic, "claude-sonnet-4-6", "test", "xhigh"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := &Account{ID: 166, Platform: tt.platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"api_key": "test-key", "model_mapping": map[string]any{"public-model": tt.mappedModel},
			}}
			svc, upstream := adaptiveCNAccountTestService(account)
			ctx, rec := newTestContext()
			err := svc.TestAccountConnection(ctx, account.ID, "public-model", tt.prompt, AccountTestModeReasoning, AccountTestOptions{ReasoningEffort: tt.effort})
			require.Error(t, err)
			require.Empty(t, upstream.requests)
			require.Contains(t, rec.Body.String(), `"type":"error"`)
		})
	}
}

func TestAccountReasoningRequiresCompleteText(t *testing.T) {
	for _, tt := range []struct{ name, platform, model, reply, partial string }{
		{"empty response", PlatformOpenAI, "gpt-5.4", "data: {\"type\":\"response.completed\"}\n", ""},
		{"truncated Claude", PlatformAnthropic, "claude-sonnet-4-6", "data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"partial\"}}", "partial"},
		{"truncated Gemini", PlatformGemini, "gemini-3.5-flash", "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"partial\"}]}}]}", "partial"},
		{"Gemini output limit", PlatformGemini, "gemini-3.5-flash", "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"partial\"}]},\"finishReason\":\"MAX_TOKENS\"}]}\n", "partial"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := &Account{ID: 168, Platform: tt.platform, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key"}}
			svc, upstream := adaptiveCNAccountTestService(account, newJSONResponse(http.StatusOK, tt.reply))
			ctx, rec := newTestContext()
			require.Error(t, svc.TestAccountConnection(ctx, account.ID, tt.model, "a question", AccountTestModeReasoning))
			require.Len(t, upstream.requests, 1)
			require.NotContains(t, rec.Body.String(), `"type":"test_complete"`)
			require.Contains(t, rec.Body.String(), `"type":"error"`)
			if tt.partial != "" {
				require.Contains(t, rec.Body.String(), tt.partial)
			}
		})
	}
}

func TestAccountReasoningKeepsScheduledProbePayload(t *testing.T) {
	account := &Account{
		ID: 169, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "test-key"},
	}
	svc, upstream := adaptiveCNAccountTestService(account, newJSONResponse(http.StatusOK, successfulResponsesProbeSSE))
	result, err := svc.RunTestBackground(context.Background(), account.ID, "gpt-5.4")
	require.NoError(t, err)
	require.Equal(t, "success", result.Status)
	require.Equal(t, "hello", result.ResponseText)
	require.Equal(t, "hi", gjson.GetBytes(upstream.lastBody, "input.0.content.0.text").String())
	require.False(t, gjson.GetBytes(upstream.lastBody, "reasoning").Exists())
}
