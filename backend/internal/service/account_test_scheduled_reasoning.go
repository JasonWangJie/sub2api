package service

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type singleAccountTestAttemptKey struct{}
type scheduledCandyRunKey struct{}

func AccountTestSingleAttempt(ctx context.Context) bool {
	return ctx != nil && ctx.Value(singleAccountTestAttemptKey{}) == true
}

func scheduledAccountAccessToken(account *Account) (string, error) {
	token := strings.TrimSpace(account.GetCredential("access_token"))
	if token == "" {
		return "", errors.New("no stored access token")
	}
	return token, nil
}

func (s *AccountTestService) geminiAccountTestAccessToken(ctx context.Context, account *Account) (string, error) {
	if AccountTestSingleAttempt(ctx) && account.Type == AccountTypeOAuth {
		return scheduledAccountAccessToken(account)
	}
	return s.geminiTokenProvider.GetAccessToken(ctx, account)
}

func scheduledCandyRun(c *gin.Context) *ScheduledReasoningTestRun {
	if c.Request == nil {
		return nil
	}
	run, _ := c.Request.Context().Value(scheduledCandyRunKey{}).(*ScheduledReasoningTestRun)
	return run
}

func (s *AccountTestService) runScheduledCandyTest(ctx context.Context, run *ScheduledReasoningTestRun) {
	run.Status = ReasoningTestInconclusive
	run.Reason = "upstream_error"
	ctx = WithHTTPUpstreamRedirectsDisabled(ctx)
	ctx = context.WithValue(ctx, singleAccountTestAttemptKey{}, true)
	ctx = context.WithValue(ctx, scheduledCandyRunKey{}, run)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = (&http.Request{}).WithContext(ctx)
	err := s.TestAccountConnection(c, run.AccountID, run.ModelID, scheduledCandyPrompts[run.Locale], AccountTestModeReasoning,
		AccountTestOptions{ReasoningEffort: reasoningTestEffortOverride(run.ReasoningEffort)})
	if ctx.Err() != nil {
		run.Status, run.Reason = ReasoningTestInconclusive, "interrupted"
	} else if err != nil && run.Status != ReasoningTestInconclusive {
		run.Status, run.Reason = ReasoningTestInconclusive, "upstream_error"
	}
}

var (
	candyThinkingBlock  = regexp.MustCompile(`(?is)<(?:think|thinking|analysis|reasoning)\s*>.*?</(?:think|thinking|analysis|reasoning)\s*>`)
	candyThinkingTag    = regexp.MustCompile(`(?i)</?(?:think|thinking|analysis|reasoning)(?:\s|>|$)`)
	candyEnglishRefusal = regexp.MustCompile(`(?im)^\s*(?:(?:i(?:'m| am) sorry|sorry|unfortunately)[ ,.!:;-]+)?(?:as an? (?:ai|language model|assistant)[^,.\n]*,\s*)?i\s+(?:(?:can(?:not|'t)|won't|will not|am (?:unable|not able) to|refuse to|must decline to)\s+(?:answer|respond(?: to)?|assist(?: with)?|help(?: with)?|comply(?: with)?|provide\s+(?:an?|the)\s+answer)\b|(?:must decline|decline to answer)\b)`)
	candyChineseRefusal = regexp.MustCompile(`(?m)^\s*(?:(?:抱歉|很抱歉|对不起|不好意思|遗憾的是)[，、：。,:!！ ]*)?(?:作为[^，,\n]{1,30}[，,]\s*)?(?:我\s*)?(?:无法|不能|不会|拒绝|不便|无法协助|无法帮助)(?:为你|为您|帮你|帮您)?(?:回答|回复|解答|处理|提供(?:这个|该|此)?(?:问题的)?答案|协助(?:这项|该|此)?请求)`)
)

func classifyScheduledCandyAnswer(run *ScheduledReasoningTestRun, answer, reason string) {
	run.Status, run.Reason = ReasoningTestInconclusive, reason
	if reason != "" {
		return
	}
	// Preserve a boundary so removed reasoning cannot join two answer fragments.
	answer = strings.TrimSpace(candyThinkingBlock.ReplaceAllString(answer, "\n"))
	switch {
	case candyThinkingTag.MatchString(answer):
		run.Reason = "incomplete"
	case answer == "":
		run.Reason = "empty_answer"
	case candyEnglishRefusal.MatchString(strings.ReplaceAll(answer, "’", "'")) || candyChineseRefusal.MatchString(answer):
		run.Reason = "refusal"
	case strings.Contains(answer, "21"):
		run.Status = ReasoningTestPassed
	default:
		run.Status = ReasoningTestFailed
		run.Reason = "missing_literal"
	}
}

type candyAnswerPart struct {
	item int64
	part int64
}

type candyAnswerStream struct {
	text        map[candyAnswerPart]string
	ignoreItems map[int64]bool
	reason      string
	finish      string
}

func (out *candyAnswerStream) answer() string {
	keys := make([]candyAnswerPart, 0, len(out.text))
	for key := range out.text {
		if !out.ignoreItems[key.item] {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b candyAnswerPart) int {
		if a.item != b.item {
			if a.item < b.item {
				return -1
			}
			return 1
		}
		if a.part < b.part {
			return -1
		}
		if a.part > b.part {
			return 1
		}
		return 0
	})
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, out.text[key])
	}
	return strings.Join(parts, "\n")
}

func setCandyProtocolFinish(out *candyAnswerStream, reason string, accepted ...string) {
	if reason == "" {
		return
	}
	out.finish = reason
	if slices.Contains(accepted, reason) {
		return
	}
	switch strings.ToLower(reason) {
	case "refusal", "refused", "safety", "recitation", "content_filter", "blocklist",
		"prohibited_content", "spii", "model_armor":
		out.reason = "refusal"
	case "tool_use", "tool_calls", "function_call", "pause_turn",
		"malformed_function_call", "unexpected_tool_call":
		out.reason = "tool_call"
	default:
		out.reason = "incomplete"
	}
}

func (out *candyAnswerStream) claudePart(index int64, block gjson.Result) {
	switch block.Get("type").String() {
	case "text":
		out.text[candyAnswerPart{part: index}] = block.Get("text").String()
	case "tool_use", "server_tool_use", "tool_result":
		out.reason = "tool_call"
	case "refusal":
		out.reason = "refusal"
	}
}

func (out *candyAnswerStream) claude(event gjson.Result) bool {
	switch event.Get("type").String() {
	case "content_block_start":
		out.claudePart(event.Get("index").Int(), event.Get("content_block"))
	case "content_block_delta":
		if event.Get("delta.type").String() == "text_delta" {
			out.text[candyAnswerPart{part: event.Get("index").Int()}] += event.Get("delta.text").String()
		}
	case "message_delta":
		setCandyProtocolFinish(out, event.Get("delta.stop_reason").String(), "end_turn", "stop_sequence")
	case "message_stop":
		return out.finish != ""
	case "error":
		out.reason = "upstream_error"
	}
	return false
}

func (out *candyAnswerStream) chat(event gjson.Result) bool {
	if event.Get("error").Exists() {
		out.reason = "upstream_error"
		return false
	}
	for i, choice := range event.Get("choices").Array() {
		index := choice.Get("index")
		if index.Int() != 0 || (!index.Exists() && i != 0) {
			continue
		}
		for _, field := range []string{"delta", "message"} {
			part := choice.Get(field)
			switch {
			case part.Get("refusal").String() != "":
				out.reason = "refusal"
			case len(part.Get("tool_calls").Array()) > 0 || part.Get("function_call").IsObject():
				out.reason = "tool_call"
			case part.Get("role").Exists() && part.Get("role").String() != "assistant":
				continue
			}
			if text := part.Get("content"); text.Type == gjson.String {
				key := candyAnswerPart{}
				if field == "delta" {
					out.text[key] += text.String()
				} else if out.text[key] == "" {
					out.text[key] = text.String()
				}
			}
		}
		setCandyProtocolFinish(out, choice.Get("finish_reason").String(), "stop")
	}
	return false
}

func (out *candyAnswerStream) responsesItem(index int64, item gjson.Result) {
	kind := item.Get("type").String()
	switch {
	case kind == "message":
		phase, role := item.Get("phase").String(), item.Get("role").String()
		out.ignoreItems[index] = phase == "commentary" || (role != "" && role != "assistant")
		if item.Get("status").String() == "incomplete" {
			out.reason = "incomplete"
		}
		for i, part := range item.Get("content").Array() {
			out.responsesPart(candyAnswerPart{item: index, part: int64(i)}, part)
		}
	case kind == "refusal":
		out.reason = "refusal"
	case strings.HasSuffix(kind, "_call"), strings.HasSuffix(kind, "_call_output"), kind == "mcp_approval_request":
		out.reason = "tool_call"
	}
}

func (out *candyAnswerStream) responsesPart(key candyAnswerPart, part gjson.Result) {
	switch part.Get("type").String() {
	case "output_text":
		if text := part.Get("text").String(); text != "" {
			out.text[key] = text
		}
	case "refusal":
		out.reason = "refusal"
	}
}

func (out *candyAnswerStream) responses(event gjson.Result) bool {
	kind := event.Get("type").String()
	index := event.Get("output_index").Int()
	key := candyAnswerPart{item: index, part: event.Get("content_index").Int()}
	switch kind {
	case "response.output_text.delta":
		out.text[key] += event.Get("delta").String()
	case "response.output_text.done":
		if text := event.Get("text").String(); text != "" {
			out.text[key] = text
		}
	case "response.refusal.delta", "response.refusal.done":
		out.reason = "refusal"
	case "response.output_item.added", "response.output_item.done":
		out.responsesItem(index, event.Get("item"))
	case "response.content_part.added", "response.content_part.done":
		out.responsesPart(key, event.Get("part"))
	case "response.completed", "response.done":
		response := event.Get("response")
		status := response.Get("status").String()
		if (status != "" && status != "completed") || (kind == "response.done" && status != "completed") {
			out.reason = "incomplete"
			return false
		}
		items := response.Get("output").Array()
		for i, item := range items {
			out.responsesItem(int64(i), item)
		}
		if len(items) == 0 && len(out.text) == 0 {
			out.text[candyAnswerPart{}] = response.Get("output_text").String()
		}
		return true
	case "response.failed", "error":
		out.reason = "upstream_error"
	case "response.incomplete", "response.cancelled":
		out.reason = "incomplete"
	default:
		if strings.HasPrefix(kind, "response.") && (strings.Contains(kind, "_call.") || strings.Contains(kind, "_call_")) {
			out.reason = "tool_call"
		}
	}
	return false
}

func (out *candyAnswerStream) gemini(event gjson.Result) bool {
	if wrapped := event.Get("response"); wrapped.IsObject() {
		event = wrapped
	}
	if event.Get("error").Exists() {
		out.reason = "upstream_error"
	}
	if block := event.Get("promptFeedback.blockReason").String(); block != "" && block != "BLOCK_REASON_UNSPECIFIED" {
		out.reason = "refusal"
	}
	for i, candidate := range event.Get("candidates").Array() {
		index := candidate.Get("index")
		if index.Int() != 0 || (!index.Exists() && i != 0) {
			continue
		}
		for _, part := range candidate.Get("content.parts").Array() {
			switch {
			case part.Get("functionCall").Exists(), part.Get("functionResponse").Exists(),
				part.Get("executableCode").Exists(), part.Get("codeExecutionResult").Exists():
				out.reason = "tool_call"
			case !part.Get("thought").Bool():
				out.text[candyAnswerPart{}] += part.Get("text").String()
			}
		}
		setCandyProtocolFinish(out, candidate.Get("finishReason").String(), "STOP")
		return out.finish != ""
	}
	return false
}

func readCandyAnswerStream(body io.Reader, protocol string) (string, string) {
	out := candyAnswerStream{text: make(map[candyAnswerPart]string), ignoreItems: make(map[int64]bool)}
	handle := map[string]func(gjson.Result) bool{
		"claude": out.claude, "chat": out.chat, "responses": out.responses, "gemini": out.gemini,
	}[protocol]
	scanner := bufio.NewScanner(io.LimitReader(body, (4<<20)+1))
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	read := 0
	for scanner.Scan() {
		read += len(scanner.Bytes()) + 1
		if read > 4<<20 {
			return "", "incomplete"
		}
		line := strings.TrimSpace(scanner.Text())
		payload, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		if !gjson.Valid(payload) {
			return "", "incomplete"
		}
		done := handle(gjson.Parse(payload))
		if out.reason != "" {
			return "", out.reason
		}
		if done {
			return out.answer(), ""
		}
	}
	if scanner.Err() != nil {
		return "", "interrupted"
	}
	if protocol == "chat" && out.finish == "stop" {
		return out.answer(), ""
	}
	return "", "incomplete"
}

func classifyCandyStream(run *ScheduledReasoningTestRun, body io.Reader, protocol string) {
	answer, reason := readCandyAnswerStream(body, protocol)
	classifyScheduledCandyAnswer(run, answer, reason)
}

func classifyCandyBedrock(run *ScheduledReasoningTestRun, body io.Reader) {
	payload, err := io.ReadAll(io.LimitReader(body, (4<<20)+1))
	if err != nil || len(payload) > 4<<20 || !gjson.ValidBytes(payload) {
		classifyScheduledCandyAnswer(run, "", "incomplete")
		return
	}
	event := gjson.ParseBytes(payload)
	out := candyAnswerStream{text: make(map[candyAnswerPart]string)}
	for i, part := range event.Get("content").Array() {
		out.claudePart(int64(i), part)
	}
	if reason := event.Get("stop_reason").String(); reason == "" && out.reason == "" {
		out.reason = "incomplete"
	} else if out.reason == "" {
		setCandyProtocolFinish(&out, reason, "end_turn", "stop_sequence")
	}
	classifyScheduledCandyAnswer(run, out.answer(), out.reason)
}

func candyHTTPError(run *ScheduledReasoningTestRun, code int) {
	run.Reason = "http_" + strconv.Itoa(code)
}
