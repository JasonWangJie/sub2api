package service

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	AccountTestModeReasoning = "reasoning"
	accountReasoningTestKey  = "account_reasoning_test"
	reasoningTestMaxTokens   = 4096
)

type accountReasoningTest struct {
	prompt  string
	effort  string
	hasText bool
}

func IsAccountReasoningTestMode(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), AccountTestModeReasoning)
}

func getAccountReasoningTest(c *gin.Context) *accountReasoningTest {
	value, _ := c.Get(accountReasoningTestKey)
	test, _ := value.(*accountReasoningTest)
	return test
}

func accountReasoningPrompt(c *gin.Context) string {
	if test := getAccountReasoningTest(c); test != nil {
		return test.prompt
	}
	return ""
}

func textTestParameters(legacyMaxTokens int, prompts []string) (string, int) {
	if len(prompts) > 0 && prompts[0] != "" {
		return prompts[0], reasoningTestMaxTokens
	}
	return "hi", legacyMaxTokens
}

func incompleteClaudeTestStop(reason string) bool {
	switch reason {
	case "max_tokens", "tool_use", "pause_turn", "model_context_window_exceeded":
		return true
	default:
		return false
	}
}

func reasoningTestModel(account *Account, modelID string) string {
	if account.IsOpenAIPassthroughEnabled() {
		return modelID
	}
	return strings.TrimSpace(account.GetMappedModel(modelID))
}

func isNonTextTestModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	name := model[strings.LastIndex(model, "/")+1:]
	if isOpenAIImageModel(name) || isImageGenerationModel(name) ||
		isGrokImageGenerationModel(name) || isGrokVideoGenerationModel(name) {
		return true
	}
	for _, prefix := range []string{
		"dall-e", "sora", "imagen-", "veo-", "lyria-", "cogview", "cogvideo",
		"text-embedding-", "gemini-embedding-", "text-moderation-", "omni-moderation-",
		"whisper-", "tts-", "gpt-realtime", "gpt-audio", "grok-voice-", "jev-",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return strings.Contains(name, "-realtime-") || strings.Contains(name, "-transcribe") ||
		strings.HasSuffix(name, "-tts") || strings.Contains(name, "-tts-") ||
		strings.Contains(name, "-native-audio")
}

// AccountReasoningModelError applies the same checks to the catalog and to a test request.
func AccountReasoningModelError(account *Account, modelID string) error {
	if account.IsTypeSafe() || account.IsSyntheticUITest() {
		return fmt.Errorf("this account does not support free-form text tests")
	}
	if modelID == "" || strings.Contains(modelID, "*") {
		return fmt.Errorf("select a concrete text model")
	}
	mappedModel := reasoningTestModel(account, modelID)
	if mappedModel == "" || isNonTextTestModel(mappedModel) {
		return fmt.Errorf("the selected model does not support text answers")
	}
	if !account.IsModelSupported(modelID) || (account.IsOpenCodeGo() && IsOpenCodeUnsupportedModel(mappedModel)) {
		return fmt.Errorf("model %q is unavailable on this account", modelID)
	}
	if account.IsBedrock() {
		if _, ok := ResolveBedrockModelID(account, modelID); !ok {
			return fmt.Errorf("model %q is unavailable on this Bedrock account", modelID)
		}
	}
	return nil
}

// ProviderReasoningTestModels supplies a provider's catalog when there is no
// explicit mapping and the legacy admin model picker would fall back to Claude.
func (a *Account) ProviderReasoningTestModels() []string {
	if allowed := a.GetConfiguredAllowedModels(); len(allowed) > 0 {
		return allowed
	}
	if catalog := a.GetUpstreamModelMetadataSnapshot(); catalog != nil {
		models := make([]string, 0, len(catalog.Models))
		for model := range catalog.Models {
			models = append(models, model)
		}
		sort.Strings(models)
		return models
	}
	if model := a.providerDefaultTestModel(); model != "" {
		return []string{model}
	}
	return nil
}

func (s *AccountTestService) testAccountReasoning(c *gin.Context, account *Account, modelID, prompt string, opts AccountTestOptions) error {
	modelID = strings.TrimSpace(modelID)
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return s.sendErrorAndEnd(c, "Enter a question")
	}
	if opts.ImageDataURL != "" || opts.AudioDataURL != "" {
		return s.sendErrorAndEnd(c, "Reasoning tests accept text only")
	}
	if err := AccountReasoningModelError(account, modelID); err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}

	effort := normalizeEffortToken(opts.ReasoningEffort)
	if strings.TrimSpace(opts.ReasoningEffort) != "" &&
		!slices.Contains(AccountReasoningEfforts(account, modelID, account.GetUpstreamModelMetadataSnapshot()), effort) {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Reasoning effort %q is unavailable for model %q", opts.ReasoningEffort, modelID))
	}
	test := &accountReasoningTest{prompt: prompt, effort: effort}
	c.Set(accountReasoningTestKey, test)
	c.Set(accountTestSuppressCompletionContextKey, true)
	err := s.runAccountReasoning(c, account, modelID, prompt)
	c.Set(accountTestSuppressCompletionContextKey, false)
	if err != nil {
		return err
	}
	if err := c.Request.Context().Err(); err != nil {
		return err
	}
	if !test.hasText {
		return s.sendErrorAndEnd(c, "The model returned no text answer")
	}
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}

func (s *AccountTestService) runAccountReasoning(c *gin.Context, account *Account, modelID, prompt string) error {
	switch {
	case account.IsOpenAI():
		return s.testOpenAIAccountConnection(c, account, modelID, prompt, AccountTestModeDefault)
	case account.IsGemini():
		return s.testGeminiAccountConnection(c, account, modelID, prompt)
	case account.IsGrok():
		return s.testGrokAccountConnection(c, account, modelID, prompt, AccountTestModeGrokText, AccountTestOptions{})
	case account.Platform == PlatformAntigravity:
		return s.routeAntigravityTest(c, account, modelID, prompt)
	case account.IsMultiProtocolAPIKey():
		protocol := account.GetAPIProtocol()
		if account.routesByModel() {
			mappedModel := reasoningTestModel(account, modelID)
			protocol = account.resolveModelRoutedProtocol(mappedModel)
			if s.openaiGatewayService != nil {
				protocol = s.openaiGatewayService.resolveUpstreamProtocolFor(c.Request.Context(), account, "", mappedModel)
			}
		}
		switch protocol {
		case APIProtocolAnthropic:
			return s.testCNProviderAnthropicConnection(c, account, modelID)
		case APIProtocolResponses:
			return s.testNativeResponsesConnection(c, account, modelID)
		default:
			return s.testCNProviderChatCompletionsConnection(c, account, modelID, prompt)
		}
	default:
		return s.testClaudeAccountConnection(c, account, modelID)
	}
}
