package dto

import "github.com/QuantumNous/new-api/relaykit/types"

// 这里不好动就不动了，本来想独立出来的（
type OpenAIModels struct {
	Id                     string               `json:"id"`
	Object                 string               `json:"object"`
	Created                int                  `json:"created"`
	OwnedBy                string               `json:"owned_by"`
	SupportedEndpointTypes []types.EndpointType `json:"supported_endpoint_types"`
	ContextLength          int                  `json:"context_length,omitempty"`
	MaxOutputTokens        int                  `json:"max_output_tokens,omitempty"`
	// Pointers so a known-false capability is still serialized. A plain bool
	// with omitempty drops every false value, leaving clients unable to tell
	// "does not reason" apart from "capability not synced yet".
	Reasoning *bool `json:"reasoning,omitempty"`
	ToolCall  *bool `json:"tool_call,omitempty"`
	// The effort levels the model actually accepts, when known. Clients
	// that only see Reasoning=true otherwise invent the full ladder
	// (none..max) for models that support, say, only none and high.
	// ReasoningOptions carries the same list in the models.dev shape.
	ReasoningEfforts []string          `json:"reasoning_efforts,omitempty"`
	ReasoningOptions []ReasoningOption `json:"reasoning_options,omitempty"`
}

// ReasoningOption is one entry of the models.dev reasoning_options list.
type ReasoningOption struct {
	Type   string   `json:"type"`
	Values []string `json:"values,omitempty"`
}

type AnthropicModel struct {
	ID          string `json:"id"`
	CreatedAt   string `json:"created_at"`
	DisplayName string `json:"display_name"`
	Type        string `json:"type"`
}

type GeminiModel struct {
	Name                       any   `json:"name"`
	BaseModelId                any   `json:"baseModelId"`
	Version                    any   `json:"version"`
	DisplayName                any   `json:"displayName"`
	Description                any   `json:"description"`
	InputTokenLimit            any   `json:"inputTokenLimit"`
	OutputTokenLimit           any   `json:"outputTokenLimit"`
	SupportedGenerationMethods []any `json:"supportedGenerationMethods"`
	Thinking                   any   `json:"thinking"`
	Temperature                any   `json:"temperature"`
	MaxTemperature             any   `json:"maxTemperature"`
	TopP                       any   `json:"topP"`
	TopK                       any   `json:"topK"`
}
