package openai

import (
	"cmp"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/channel/openrouter"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/common_handler"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/tokenkit"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
)

func OaiStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, common.LogText("invalid response or response body"))
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)
	defer helper.GetAndRemoveMaskSession(c.GetString(common.RequestIdKey))

	model := info.UpstreamModelName
	var responseId string
	var createAt int64 = 0
	var systemFingerprint string
	var containStreamUsage bool
	var responseTextBuilder strings.Builder
	var toolCount int
	var hasContent bool
	var usage = &dto.Usage{}
	var lastStreamData string
	var secondLastStreamData string // 保留倒数第二个stream data；部分兼容网关把完整usage放在倒数第二个事件
	seenStreamToolCalls := make(map[string]struct{})
	var streamFunctionCallNames []string
	// 上游以 HTTP 200 + SSE 事件携带 base_resp 上报的错误（MiniMax 等），非空时
	// 空流守卫改用精确文案，便于客户端与管理员日志定位失败原因。
	var upstreamStreamErr string

	scanChatStream(c, resp, info, func(data string, sr *helper.StreamResult) {
		if lastStreamData != "" {
			if err := common_handler.HandleStreamFormat(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent); err != nil {
				common.SysLog(common.LogText("error handling stream format: %s", err.Error()))
				sr.Error(err)
			}
		}
		if len(data) > 0 {
			if lastStreamData != "" {
				secondLastStreamData = lastStreamData
			}

			lastStreamData = data
			hasContent = hasContent || probeStreamChoices(info, data, seenStreamToolCalls, &streamFunctionCallNames, &upstreamStreamErr)
			if err := processTokenData(info, data, &responseTextBuilder, &toolCount); err != nil {
				logger.LogError(c, common.LogText("error processing stream token data: %s", err.Error()))
				sr.Error(err)
			}
		}
	})

	// 上游在未写出任何可用内容时结束（空响应/仅角色或垃圾事件）：
	// 返回可重试错误，让重试循环换 key/渠道重发，避免向客户端返回 200 + 空流。
	outcome := info.StreamStatus.ResponseOutcome()
	// responseTextBuilder/toolCount 仅在 chat/completions 模式下累积；其他模式
	// （如 Claude 格式的 RelayModeUnknown）靠 observeStreamChoices 的 hasContent 判定可用内容。
	usableStream := responseTextBuilder.Len() > 0 || toolCount > 0 || hasContent
	retryableEnd := slices.Contains([]relaycommon.StreamEndReason{
		relaycommon.StreamEndReasonEOF,
		relaycommon.StreamEndReasonScannerErr,
		relaycommon.StreamEndReasonTimeout,
		relaycommon.StreamEndReasonDone,
	}, info.StreamStatus.EndReason)
	if !usableStream && retryableEnd &&
		slices.Contains([]string{string(relaycommon.ResponseOutcomeUnknown), string(relaycommon.ResponseOutcomeFailed)}, outcome) &&
		!c.Writer.Written() {
		// SSE 头已设置过 Content-Type；覆盖为 JSON，避免最终 502 响应头撒谎。
		// 下次尝试渲染 SSE 时 common.CustomEvent.WriteContentType 会无条件改回 text/event-stream
		// （SetEventStreamHeaders 因 event_stream_headers_set 标志不会重写）。
		c.Header("Content-Type", "application/json; charset=utf-8")
		if upstreamStreamErr != "" {
			return nil, types.NewOpenAIError(
				fmt.Errorf("upstream stream error (%s, reason=%s, received=%d)",
					upstreamStreamErr, info.StreamStatus.EndReason, info.ReceivedResponseCount),
				types.ErrorCodeBadResponse, http.StatusBadGateway)
		}
		return nil, types.NewOpenAIError(
			fmt.Errorf("upstream stream ended without usable data (reason=%s, received=%d)",
				info.StreamStatus.EndReason, info.ReceivedResponseCount),
			types.ErrorCodeBadResponse, http.StatusBadGateway)
	}

	// 处理最后的响应
	shouldSendLastResp := true
	if err := handleLastResponse(lastStreamData, &responseId, &createAt, &systemFingerprint, &model, &usage,
		&containStreamUsage, info, &shouldSendLastResp); err != nil {
		logger.LogError(c, common.LogText("error handling last response: %s, lastStreamData: [%s]", err.Error(), lastStreamData))
	}

	// 部分兼容网关把完整的累计usage附在倒数第二个事件上，随后发送一个空的最后事件。
	// 仅当最后一个事件没有有效usage时，回退到倒数第二个事件的完整快照。
	usageFrame := lastStreamData
	if !containStreamUsage && secondLastStreamData != "" {
		var streamResp struct {
			Usage *dto.Usage `json:"usage"`
		}
		err := common.Unmarshal([]byte(secondLastStreamData), &streamResp)
		if err == nil && streamResp.Usage != nil &&
			streamResp.Usage.PromptTokens > 0 &&
			(streamResp.Usage.CompletionTokens > 0 || streamResp.Usage.TotalTokens > 0) {
			usage = dto.MergeUsageNonZero(usage, streamResp.Usage)
			containStreamUsage = true
			usageFrame = secondLastStreamData

			if common.DebugEnabled {
				logger.LogDebug(c, "usage extracted from second last SSE: PromptTokens=%d, CompletionTokens=%d, TotalTokens=%d, InputTokens=%d, OutputTokens=%d",
					usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
					usage.InputTokens, usage.OutputTokens)
			}
		}
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		if shouldSendLastResp {
			_ = common_handler.SendStreamData(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
		}
	}

	if !containStreamUsage {
		usage = service.ResponseText2Usage(c, responseTextBuilder.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		usage.CompletionTokens += toolCount * 7
	} else {
		service.EstimateForwardedOutput(info, info.Generation.Usage, responseTextBuilder.String)
	}

	applyUsagePostProcessing(info, usage, common.StringToByteSlice(usageFrame))

	common_handler.HandleFinalResponse(c, info, lastStreamData, responseId, createAt, model, systemFingerprint, usage, containStreamUsage)

	return usage, nil
}

// scanChatStream 在任何转换、缓冲或补尾帧之前采集 Chat 上游的原始用量、
// 工具调用和终态。首字时间属于整个请求，不能用于判断本次尝试是否有输出。
func scanChatStream(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, handle func(string, *helper.StreamResult)) {
	seen := make(map[string]struct{})
	var names []string
	var convertedText strings.Builder
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		frame := observeStreamChoices(info, data, seen, &names)
		// 转 Claude 和 Gemini 时，客户端的 RelayMode 不会走 Chat 的文本估算。
		// 复用已解码的上游帧，避免改变给客户端补发的 usage。
		if frame != nil && (info.RelayFormat == types.RelayFormatClaude || info.RelayFormat == types.RelayFormatGemini) {
			for _, choice := range frame.Choices {
				convertedText.WriteString(ojson.ParseBytes(choice.Delta.Content).Str)
				convertedText.WriteString(cmp.Or(ojson.ParseBytes(choice.Delta.ReasoningContent).Str, ojson.ParseBytes(choice.Delta.Reasoning).Str))
			}
		}
		for _, name := range names {
			info.CountBillableToolCall(dto.BuildInCallFunctionCall, name)
		}
		names = names[:0]
		handle(data, sr)
	}, helper.WithFirstResponsePredicate(hasOpenAIStreamOutput))
	if convertedText.Len() > 0 {
		service.EstimateForwardedOutput(info, info.Generation.Usage, convertedText.String)
	}
	info.StreamStatus.RequireTerminal()
}

func observeChatFinishReason(info *relaycommon.RelayInfo, reason *string) {
	if reason == nil || *reason == "" {
		return
	}
	if *reason == "error" {
		info.StreamStatus.MarkFailed("", "", 0)
		return
	}
	if *reason == constant.FinishReasonContentFilter {
		info.PerformanceBusinessRejection = true
	}
	info.StreamStatus.MarkCompleted()
}

// ObserveChatStreamOutcome reads the original Chat frame before a provider
// rewrites it. Adaptors with their own token accounting can ignore the frame.
func ObserveChatStreamOutcome(info *relaycommon.RelayInfo, data string) *chatStreamFrame {
	var frame chatStreamFrame
	if err := common.UnmarshalJsonStr(data, &frame); err != nil {
		return nil
	}
	for _, choice := range frame.Choices {
		info.Generation.HasOutput = info.Generation.HasOutput || hasNonEmptyJSONValue(choice.Text) || choice.Delta.hasOutput()
		observeChatFinishReason(info, choice.FinishReason)
	}
	if upstream := dto.GetOpenAIError(frame.Error); upstream != nil && upstream.Message != "" {
		info.StreamStatus.MarkFailed("", upstream.Type, 0)
	}
	info.Generation.HasOutput = info.Generation.HasOutput || service.UsageHasOutputTokens(frame.Usage)
	return &frame
}

// observeStreamChoices keeps even partial usage frames. The final chunk may
// contain only a finish reason, or omit counts reported earlier.
func observeStreamChoices(info *relaycommon.RelayInfo, data string, seen map[string]struct{}, names *[]string) *chatStreamFrame {
	streamResponse := ObserveChatStreamOutcome(info, data)
	if streamResponse == nil {
		return nil
	}
	if u := streamResponse.Usage; u != nil {
		service.ObserveChatUsage(info, u, ojson.Get(data, "usage"))
	}
	for _, choice := range streamResponse.Choices {
		var calls []dto.ToolCallResponse
		if len(choice.Delta.ToolCalls) == 0 || common.Unmarshal(choice.Delta.ToolCalls, &calls) != nil {
			continue
		}
		for i, tc := range calls {
			name := strings.TrimSpace(tc.Function.Name)
			if name == "" {
				continue
			}
			toolIdx := i
			if tc.Index != nil {
				toolIdx = *tc.Index
			}
			fallbackKey := fmt.Sprintf("index\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			activeKey := fmt.Sprintf("active\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			callID := strings.TrimSpace(tc.ID)
			if callID != "" {
				idKey := fmt.Sprintf("id\x00%d\x00%s", choice.Index, callID)
				if _, ok := seen[idKey]; ok {
					continue
				}
				seen[idKey] = struct{}{}
				seen[activeKey] = struct{}{}
				if _, delayedID := seen[fallbackKey]; delayedID {
					delete(seen, fallbackKey)
					continue
				}
			} else {
				if _, ok := seen[fallbackKey]; ok {
					continue
				}
				if _, ok := seen[activeKey]; ok {
					continue
				}
				seen[fallbackKey] = struct{}{}
				seen[activeKey] = struct{}{}
			}
			*names = append(*names, name)
		}
	}
	return streamResponse
}

// probeStreamChoices records the
// finish reason facts used by health sampling from one parsed chunk. It reports
// whether any choice carried usable content (text, reasoning or tool calls) so
// stream usability can be judged independent of RelayMode. When the chunk carries
// a non-zero base_resp envelope the upstream status is recorded on info.StreamStatus
// and, if baseRespErr is non-nil, formatted into it for the empty-stream guard.
func probeStreamChoices(info *relaycommon.RelayInfo, data string, seen map[string]struct{}, names *[]string, baseRespErr *string) bool {
	var streamResponse dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
		return false
	}
	if br := streamResponse.BaseResp; br != nil && br.StatusCode != 0 {
		if baseRespErr != nil {
			*baseRespErr = fmt.Sprintf("code=%d, msg=%s", br.StatusCode, br.StatusMsg)
		}
		info.StreamStatus.RecordError(fmt.Sprintf("upstream base_resp error %d: %s", br.StatusCode, br.StatusMsg))
	}
	hasContent := false
	for _, choice := range streamResponse.Choices {
		if choice.Delta.GetContentString() != "" ||
			choice.Delta.GetReasoningContent() != "" ||
			len(choice.Delta.ToolCalls) > 0 {
			hasContent = true
		}
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			if *choice.FinishReason == constant.FinishReasonContentFilter {
				info.PerformanceBusinessRejection = true
			}
			info.StreamStatus.MarkCompleted()
		}
		for i, tc := range choice.Delta.ToolCalls {
			name := strings.TrimSpace(tc.Function.Name)
			if name == "" {
				continue
			}
			toolIdx := i
			if tc.Index != nil {
				toolIdx = *tc.Index
			}
			fallbackKey := fmt.Sprintf("index\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			activeKey := fmt.Sprintf("active\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			callID := strings.TrimSpace(tc.ID)
			if callID != "" {
				idKey := fmt.Sprintf("id\x00%d\x00%s", choice.Index, callID)
				if _, ok := seen[idKey]; ok {
					continue
				}
				seen[idKey] = struct{}{}
				seen[activeKey] = struct{}{}
				if _, delayedID := seen[fallbackKey]; delayedID {
					delete(seen, fallbackKey)
					continue
				}
			} else {
				if _, ok := seen[fallbackKey]; ok {
					continue
				}
				if _, ok := seen[activeKey]; ok {
					continue
				}
				seen[fallbackKey] = struct{}{}
				seen[activeKey] = struct{}{}
			}
			*names = append(*names, name)
		}
	}
	return hasContent
}

func decodeChatResponse(c *gin.Context, info *relaycommon.RelayInfo, status int, responseBody []byte, response *dto.OpenAITextResponse) *types.NewAPIError {
	err := common.Unmarshal(responseBody, response)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := response.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return types.WithOpenAIError(*oaiError, status)
	}

	info.ObserveResponseModel(response.Model)
	// Preserve usage before prompt estimation or protocol conversion can replace it.
	service.ObserveChatUsage(info, &response.Usage, ojson.GetBytes(responseBody, "usage"))
	service.EstimateForwardedOutput(info, info.Generation.Usage, func() string {
		var text strings.Builder
		for i := range response.Choices {
			message := &response.Choices[i].Message
			text.WriteString(message.StringContent())
			text.WriteString(message.GetReasoningContent())
		}
		return text.String()
	})
	ObserveChatOutcome(c, info, responseBody, response.Choices, &response.Usage)
	for _, choice := range response.Choices {
		for _, tc := range choice.Message.ParseToolCalls() {
			info.CountBillableToolCallOnce(dto.BuildInCallFunctionCall, tc.Function.Name, tc.ID)
		}
	}
	info.ApplyVendorToolUsage(responseBody)
	return nil
}

// ObserveChatOutcome records output and completion before provider-specific
// usage normalization. It never writes a response or decides whether to retry.
func ObserveChatOutcome(c *gin.Context, info *relaycommon.RelayInfo, responseBody []byte, choices []dto.OpenAITextResponseChoice, usage *dto.Usage) {
	info.Generation.JSONUnfinished = true
	info.Generation.HasOutput = service.UsageHasOutputTokens(usage)
	for _, choice := range choices {
		if text, _ := choice.Message.Content.(string); text != "" || choice.Message.GetReasoningContent() != "" {
			info.Generation.HasOutput = true
		}
		if choice.FinishReason != "" && choice.FinishReason != "error" {
			info.Generation.JSONUnfinished = false
		}
		if choice.FinishReason == constant.FinishReasonContentFilter {
			info.PerformanceBusinessRejection = true
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "openai_finish_reason=content_filter")
		}
	}
	if !info.Generation.HasOutput && len(choices) > 0 {
		info.Generation.HasOutput = chatHasOutput(responseBody)
	}
}

func OpenaiHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	var simpleResponse dto.OpenAITextResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	logger.LogDebug(c, "upstream response body: %s", responseBody)
	// Unmarshal to simpleResponse
	if info.ChannelType == constant.ChannelTypeOpenRouter && info.ChannelOtherSettings.IsOpenRouterEnterprise() {
		// 尝试解析为 openrouter enterprise
		var enterpriseResponse openrouter.OpenRouterEnterpriseResponse
		err = common.Unmarshal(responseBody, &enterpriseResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
		if enterpriseResponse.Success {
			responseBody = enterpriseResponse.Data
		} else {
			logger.LogError(c, common.LogText("openrouter enterprise response success=false, data: %s", enterpriseResponse.Data))
			return nil, types.NewOpenAIError(fmt.Errorf("openrouter response success=false"), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}

	if apiErr := decodeChatResponse(c, info, resp.StatusCode, responseBody, &simpleResponse); apiErr != nil {
		return nil, apiErr
	}

	if br := simpleResponse.BaseResp; br != nil && br.StatusCode != 0 {
		return nil, types.NewOpenAIError(fmt.Errorf("upstream error (code=%d, msg=%s)", br.StatusCode, br.StatusMsg), types.ErrorCodeBadResponse, http.StatusBadGateway)
	}

	forceFormat := false
	if info.ChannelSetting.ForceFormat {
		forceFormat = true
	}

	usageModified := false
	if simpleResponse.Usage.PromptTokens == 0 {
		completionTokens := simpleResponse.Usage.CompletionTokens
		if completionTokens == 0 {
			for _, choice := range simpleResponse.Choices {
				ctkm := tokenkit.Count(info.UpstreamModelName, choice.Message.StringContent()+choice.Message.GetReasoningContent())
				completionTokens += ctkm
			}
		}
		fallbackUsage := &dto.Usage{
			PromptTokens:     info.GetEstimatePromptTokens(),
			CompletionTokens: completionTokens,
			TotalTokens:      info.GetEstimatePromptTokens() + completionTokens,
		}
		simpleResponse.Usage = *fallbackUsage
		usageModified = true
	}

	applyUsagePostProcessing(info, &simpleResponse.Usage, responseBody)

	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		if usageModified {
			usageJSON, err := common.Marshal(simpleResponse.Usage)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
			responseBody, err = ojson.SetRawBytes(responseBody, "usage", usageJSON)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
		}
		if forceFormat {
			responseBody, err = common.Marshal(simpleResponse)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		} else {
			break
		}
	case types.RelayFormatClaude:
		convertResult, err := service.ConvertResponse(c, info, types.RelayFormatClaude, &simpleResponse)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		claudeRespStr, err := common.Marshal(convertResult.Value)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = claudeRespStr
	case types.RelayFormatGemini:
		convertResult, err := service.ConvertResponse(c, info, types.RelayFormatGemini, &simpleResponse)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		geminiRespStr, err := common.Marshal(convertResult.Value)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = geminiRespStr
	}

	isMasking := false
	if info != nil && info.ChannelMeta != nil && info.ChannelOtherSettings.PrivacySecretMasking {
		isMasking = true
	} else if gs := model_setting.GetGlobalSettings(); gs != nil && gs.PrivacySecretMaskingEnabled {
		isMasking = true
	}
	if isMasking && c != nil {
		if maskSession := helper.GetAndRemoveMaskSession(c.GetString(common.RequestIdKey)); maskSession != nil {
			responseBody = []byte(maskSession.UnmaskSecrets(string(responseBody)))
		}
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &simpleResponse.Usage, nil
}
