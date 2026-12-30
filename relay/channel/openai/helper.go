package openai

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"

	"github.com/samber/lo"
)

type openAIMessageOutput struct {
	Content          json.RawMessage `json:"content"`
	ReasoningContent json.RawMessage `json:"reasoning_content"`
	Reasoning        json.RawMessage `json:"reasoning"`
	ReasoningDetails json.RawMessage `json:"reasoning_details"`
	Refusal          json.RawMessage `json:"refusal"`
	ToolCalls        json.RawMessage `json:"tool_calls"`
	FunctionCall     json.RawMessage `json:"function_call"`
	Audio            json.RawMessage `json:"audio"`
	Annotations      json.RawMessage `json:"annotations"`
	Images           json.RawMessage `json:"images"`
}

// Keep raw content because compatible Chat providers may use an array of parts.
type chatStreamFrame struct {
	Choices []struct {
		Index        int                 `json:"index"`
		FinishReason *string             `json:"finish_reason"`
		Text         json.RawMessage     `json:"text"`
		Delta        openAIMessageOutput `json:"delta"`
	} `json:"choices"`
	Error any        `json:"error"`
	Usage *dto.Usage `json:"usage"`
}

func (m *openAIMessageOutput) hasOutput() bool {
	return hasChatContent(m.Content) || hasNonEmptyJSONValue(m.ReasoningContent) ||
		hasNonEmptyJSONValue(m.Reasoning) || hasNonEmptyJSONValue(m.ReasoningDetails) ||
		hasNonEmptyJSONValue(m.Refusal) || hasNonEmptyJSONValue(m.ToolCalls) ||
		hasNonEmptyJSONValue(m.FunctionCall) || hasNonEmptyJSONValue(m.Audio) ||
		hasNonEmptyJSONValue(m.Annotations) || hasNonEmptyJSONValue(m.Images)
}

// A content array may contain only empty text placeholders. Preserve actual
// whitespace tokens and non-text parts even when the upstream reports zero.
func hasChatContent(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '[' {
		return hasNonEmptyJSONValue(raw)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := common.Unmarshal(raw, &parts); err != nil {
		return true
	}
	for _, part := range parts {
		if part.Text != "" || (part.Type != "" && part.Type != "text" && part.Type != "output_text") {
			return true
		}
	}
	return false
}

func chatHasOutput(body []byte) bool {
	var reply struct {
		Choices []struct {
			Text    json.RawMessage     `json:"text"`
			Message openAIMessageOutput `json:"message"`
		} `json:"choices"`
	}
	if err := common.Unmarshal(body, &reply); err != nil {
		return true
	}
	for _, choice := range reply.Choices {
		if hasNonEmptyJSONValue(choice.Text) || choice.Message.hasOutput() {
			return true
		}
	}
	return false
}

type openAIStreamOutputProbe struct {
	Choices []struct {
		Text  json.RawMessage `json:"text"`
		Delta struct {
			Content          json.RawMessage `json:"content"`
			ReasoningContent json.RawMessage `json:"reasoning_content"`
			Reasoning        json.RawMessage `json:"reasoning"`
			ReasoningDetails json.RawMessage `json:"reasoning_details"`
			Refusal          json.RawMessage `json:"refusal"`
			ToolCalls        json.RawMessage `json:"tool_calls"`
			FunctionCall     json.RawMessage `json:"function_call"`
			Audio            json.RawMessage `json:"audio"`
			Annotations      json.RawMessage `json:"annotations"`
			Images           json.RawMessage `json:"images"`
		} `json:"delta"`
	} `json:"choices"`
}

func hasNonEmptyJSONValue(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte(`""`)) {
		return false
	}
	if len(b) >= 2 && ((b[0] == '[' && b[len(b)-1] == ']') || (b[0] == '{' && b[len(b)-1] == '}')) {
		return len(bytes.TrimSpace(b[1:len(b)-1])) > 0
	}
	return true
}

// hasOpenAIStreamOutput reports whether an OpenAI Chat Completions or
// Completions SSE data payload carries generated output rather than role-only,
// empty-content, keepalive, or usage-only metadata.
func hasOpenAIStreamOutput(data string) bool {
	var chunk openAIStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if hasNonEmptyJSONValue(choice.Text) ||
			hasNonEmptyJSONValue(choice.Delta.Content) ||
			hasNonEmptyJSONValue(choice.Delta.ReasoningContent) ||
			hasNonEmptyJSONValue(choice.Delta.Reasoning) ||
			hasNonEmptyJSONValue(choice.Delta.ReasoningDetails) ||
			hasNonEmptyJSONValue(choice.Delta.Refusal) ||
			hasNonEmptyJSONValue(choice.Delta.ToolCalls) ||
			hasNonEmptyJSONValue(choice.Delta.FunctionCall) ||
			hasNonEmptyJSONValue(choice.Delta.Audio) ||
			hasNonEmptyJSONValue(choice.Delta.Annotations) ||
			hasNonEmptyJSONValue(choice.Delta.Images) {
			return true
		}
	}
	return false
}

func ProcessStreamResponse(streamResponse dto.ChatCompletionsStreamResponse, responseTextBuilder *strings.Builder, toolCount *int) error {
	for _, choice := range streamResponse.Choices {
		responseTextBuilder.WriteString(choice.Delta.GetContentString())
		responseTextBuilder.WriteString(choice.Delta.GetReasoningContent())
		if choice.Delta.ToolCalls != nil {
			if len(choice.Delta.ToolCalls) > *toolCount {
				*toolCount = len(choice.Delta.ToolCalls)
			}
			for _, tool := range choice.Delta.ToolCalls {
				responseTextBuilder.WriteString(tool.Function.Name)
				responseTextBuilder.WriteString(tool.Function.Arguments)
			}
		}
	}
	return nil
}

func processTokenData(info *relaycommon.RelayInfo, data string, responseTextBuilder *strings.Builder, toolCount *int) error {
	switch info.RelayMode {
	case relayconstant.RelayModeChatCompletions:
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			return err
		}
		info.ObserveResponseModel(streamResponse.Model)
		return ProcessStreamResponse(streamResponse, responseTextBuilder, toolCount)
	case relayconstant.RelayModeCompletions:
		var streamResponse dto.CompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			return err
		}
		processCompletionsStreamResponse(streamResponse, responseTextBuilder)
	}
	return nil
}

func processCompletionsStreamResponse(streamResponse dto.CompletionsStreamResponse, responseTextBuilder *strings.Builder) {
	for _, choice := range streamResponse.Choices {
		responseTextBuilder.WriteString(choice.Text)
	}
}

func handleLastResponse(lastStreamData string, responseId *string, createAt *int64,
	systemFingerprint *string, model *string, usage **dto.Usage,
	containStreamUsage *bool, info *relaycommon.RelayInfo,
	shouldSendLastResp *bool) error {

	var lastStreamResponse dto.ChatCompletionsStreamResponse
	if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &lastStreamResponse); err != nil {
		return err
	}

	*responseId = lastStreamResponse.Id
	*createAt = lastStreamResponse.Created
	*systemFingerprint = lastStreamResponse.GetSystemFingerprint()
	*model = lastStreamResponse.Model

	if service.ValidUsage(lastStreamResponse.Usage) {
		*containStreamUsage = true
		*usage = dto.MergeUsageNonZero(*usage, lastStreamResponse.Usage)
		if !info.ShouldIncludeUsage {
			*shouldSendLastResp = lo.SomeBy(lastStreamResponse.Choices, func(choice dto.ChatCompletionsStreamResponseChoice) bool {
				return choice.Delta.GetContentString() != "" || choice.Delta.GetReasoningContent() != ""
			})
		}
	}

	return nil
}
