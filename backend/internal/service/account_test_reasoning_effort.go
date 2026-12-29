package service

import (
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

func AccountReasoningEfforts(account *Account, modelID string, snapshot *UpstreamModelMetadataSnapshot) []string {
	model := reasoningTestModel(account, modelID)
	if account.IsOpenAIOAuthLike() {
		model = normalizeOpenAIModelForUpstream(account, model)
	}
	if account.IsBedrock() {
		model, _ = ResolveBedrockModelID(account, modelID)
		if !claude.IsSonnet55(model) && claude.Claude56ModelID(model) == "" {
			return nil
		}
	}
	name := strings.ToLower(model[strings.LastIndex(model, "/")+1:])
	if account.IsGemini() || (account.Platform == PlatformAntigravity && strings.HasPrefix(name, "gemini-")) {
		if geminiModelNameCarriesThinkingTier(name) {
			return nil
		}
		switch geminiThinkingParamForModel(name) {
		case geminiThinkingParamBudget:
			return []string{"minimal", "low", "medium", "high"}
		case geminiThinkingParamLevel:
			var levels []string
			for _, effort := range []string{"minimal", "low", "medium", "high"} {
				if geminiThinkingLevelFor(name, claudeThinkingIntent{tier: effort}) == effort {
					levels = append(levels, effort)
				}
			}
			return levels
		default:
			return nil
		}
	}
	if levels := claude.EffortLevelsForModel(model); len(levels) > 0 {
		if account.Platform == PlatformAntigravity && account.Type != AccountTypeAPIKey {
			return []string{"low", "medium", "high"}
		}
		return levels
	}
	if isGLMThreeTierForcedThinkingModel(name) || isDeepSeekCodexModel(name) {
		return []string{"low", "high", "max"}
	}
	if grokSupportsReasoningEffort(name) {
		return reasoningTestEffortNames(configuredCodexGrokReasoningLevels(name))
	}
	if snapshot != nil {
		if levels := snapshot.Models[model].SupportedReasoningLevels; len(levels) > 0 {
			return slices.DeleteFunc(slices.Clone(levels), func(level string) bool {
				return !slices.Contains([]string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}, level) ||
					openai.ValidateGPT61ReasoningEffort(name, level) != nil
			})
		}
	}
	if isOpenAICodexReasoningGPTModel(name) {
		levels := reasoningTestEffortNames(configuredCodexGPTReasoningLevels(name))
		if openai.IsGPT61TerraModelSpelling(name) {
			levels = append([]string{"none"}, levels...)
		}
		return levels
	}
	for _, family := range []string{"o1", "o3", "o4-mini", "gpt-oss"} {
		if name == family || strings.HasPrefix(name, family+"-") {
			if name == "o1-mini" || strings.HasPrefix(name, "o1-preview") || strings.HasPrefix(name, "o1-mini-") {
				return nil
			}
			return []string{"low", "medium", "high"}
		}
	}
	return nil
}

func reasoningTestEffortNames(levels []configuredCodexReasoningLevel) []string {
	names := make([]string, 0, len(levels))
	for _, level := range levels {
		// Codex CLI's automatic delegation setting is not a text API effort.
		if level.Effort != "ultra" {
			names = append(names, level.Effort)
		}
	}
	return names
}

func accountReasoningEffort(c *gin.Context) string {
	if test := getAccountReasoningTest(c); test != nil {
		return test.effort
	}
	return ""
}

func applyAccountClaudeEffort(payload map[string]any, model, effort string) {
	if effort == "" {
		return
	}
	payload["output_config"] = map[string]any{"effort": effort}
	model = strings.ToLower(model[strings.LastIndex(model, "/")+1:])
	switch {
	case isGLMThreeTierForcedThinkingModel(model), isDeepSeekCodexModel(model):
		payload["thinking"] = map[string]any{"type": "enabled"}
	case len(claude.EffortLevelsForModel(model)) > 0 && !strings.Contains(model, "opus-4-5"):
		payload["thinking"] = map[string]any{"type": "adaptive"}
		delete(payload, "temperature")
	}
}

func applyAccountGeminiEffort(payload []byte, model, effort string) []byte {
	if effort == "" {
		return payload
	}
	intent := claudeThinkingIntent{tier: effort}
	switch geminiThinkingParamForModel(model) {
	case geminiThinkingParamLevel:
		return setGeminiThinkingField(payload, "thinkingLevel", geminiThinkingLevelFor(model, intent))
	case geminiThinkingParamBudget:
		if budget, ok := geminiThinkingBudgetFor(model, intent); ok {
			return setGeminiThinkingField(payload, "thinkingBudget", budget)
		}
	}
	return payload
}

func applyAccountResponsesEffort(payload []byte, effort string) ([]byte, error) {
	if effort == "" {
		return payload, nil
	}
	return sjson.SetBytes(payload, "reasoning.effort", effort)
}

func antigravityAccountTestThinking(effort string) *antigravity.ThinkingConfig {
	var budget int
	switch effort {
	case "low":
		budget = geminiThinkingBudgetLowMax
	case "medium":
		budget = geminiThinkingBudgetMediumMax
	case "high":
		budget = antigravity.ClaudeAdaptiveHighThinkingBudgetTokens
	default:
		return nil
	}
	return &antigravity.ThinkingConfig{Type: "enabled", BudgetTokens: budget}
}
