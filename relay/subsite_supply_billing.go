package relay

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// 自营普通余额仅接受能按本地文本计量的请求。外部缓存和托管工具需要可信用量。
func subsiteSupplyTextRequest(request dto.Request) bool {
	switch req := request.(type) {
	case *dto.GeneralOpenAIRequest:
		if req.N != nil && *req.N != 1 {
			return false
		}
		if req.Prompt != nil || req.Input != nil || req.Prefix != nil || req.Suffix != nil ||
			req.Instruction != "" || req.Functions != nil || strings.HasSuffix(req.Model, "search-preview") {
			return false
		}
		if len(req.Modalities) != 0 && string(req.Modalities) != "null" {
			var modalities []string
			if common.Unmarshal(req.Modalities, &modalities) != nil ||
				slices.ContainsFunc(modalities, func(mode string) bool { return mode != "text" }) {
				return false
			}
		}
		for _, message := range req.Messages {
			if len(message.Tools) > 0 {
				return false
			}
			for _, part := range message.ParseContent() {
				if part.Type != dto.ContentTypeText {
					return false
				}
			}
		}
		return req.WebSearchOptions == nil && req.Audio == nil && req.ExtraBody == nil &&
			req.ImageConfig == nil && req.Prediction == nil && req.SearchParameters == nil &&
			req.EnableSearch == nil && req.SearchOptions == nil && req.WebSearch == nil &&
			!slices.ContainsFunc(req.Tools, func(tool dto.ToolCallRequest) bool {
				return tool.Type != "function" && tool.Type != "custom"
			})
	case *dto.ClaudeRequest:
		if req.Container != nil || req.McpServers != nil || req.ContextManagement != nil {
			return false
		}
		for _, block := range req.ParseSystem() {
			if block.Type != "text" {
				return false
			}
		}
		for _, message := range req.Messages {
			if message.IsStringContent() {
				continue
			}
			blocks, err := message.ParseContent()
			if err != nil {
				return false
			}
			for _, block := range blocks {
				switch block.Type {
				case "text", "thinking", "tool_use":
				case "tool_result":
					if !block.IsStringContent() && slices.ContainsFunc(block.ParseMediaContent(), func(part dto.ClaudeMediaMessage) bool {
						return part.Type != "text"
					}) {
						return false
					}
				default:
					return false
				}
			}
		}
		if req.Tools != nil {
			encoded, err := common.Marshal(req.Tools)
			var tools []struct{ Type string }
			if err != nil || common.Unmarshal(encoded, &tools) != nil ||
				slices.ContainsFunc(tools, func(tool struct{ Type string }) bool {
					return tool.Type != "" && tool.Type != "custom"
				}) {
				return false
			}
		}
		return true
	case *dto.OpenAIResponsesRequest:
		if req.PreviousResponseID != "" || req.Conversation != nil || req.Prompt != nil || req.Preset != nil {
			return false
		}
		var tools []map[string]any
		if len(req.Tools) > 0 && common.Unmarshal(req.Tools, &tools) != nil {
			return false
		}
		for _, tool := range tools {
			if tool["type"] != "function" && tool["type"] != "custom" {
				return false
			}
		}
		if common.GetJsonType(req.Input) == "string" {
			return true
		}
		// A message can also have string content. Parse its wire content separately.
		var items []map[string]any
		if common.Unmarshal(req.Input, &items) != nil || len(items) == 0 {
			return false
		}
		for _, item := range items {
			switch item["type"] {
			case nil, "", "message":
				if _, ok := item["content"].(string); ok {
					continue
				}
				parts, ok := item["content"].([]any)
				if !ok || slices.ContainsFunc(parts, func(part any) bool {
					fields, ok := part.(map[string]any)
					return !ok || fields["type"] != "input_text" && fields["type"] != "output_text"
				}) {
					return false
				}
			case "function_call", "custom_tool_call", "function_call_output", "custom_tool_call_output":
				field := "output"
				switch item["type"] {
				case "function_call":
					field = "arguments"
				case "custom_tool_call":
					field = "input"
				}
				if _, ok := item[field].(string); !ok {
					return false
				}
			default:
				return false
			}
		}
		return true
	case *dto.EmbeddingRequest:
		switch input := req.Input.(type) {
		case string:
			return input != ""
		case []any:
			return len(input) > 0 && !slices.ContainsFunc(input, func(item any) bool {
				switch value := item.(type) {
				case string:
					return value == ""
				case map[string]any:
					return value["type"] != dto.ContentTypeText
				default:
					return true
				}
			})
		}
	case *dto.GeminiChatRequest:
		config := req.GenerationConfig
		if req.CachedContent != "" || req.ContinuationToken != nil || len(req.Requests) != 0 ||
			config.CandidateCount != nil && *config.CandidateCount != 1 ||
			config.SpeechConfig != nil || config.ImageConfig != nil ||
			slices.ContainsFunc(config.ResponseModalities, func(mode string) bool { return !strings.EqualFold(mode, "TEXT") }) ||
			(req.ToolConfig != nil && req.ToolConfig.RetrievalConfig != nil) {
			return false
		}
		if len(req.Tools) > 0 {
			var tools []map[string]any
			if common.Unmarshal(req.Tools, &tools) != nil {
				return false
			}
			for _, tool := range tools {
				for field := range tool {
					if field != "functionDeclarations" && field != "function_declarations" {
						return false
					}
				}
			}
		}
		if req.SystemInstructions != nil && !subsiteGeminiTextParts(req.SystemInstructions.Parts) {
			return false
		}
		for _, content := range req.Contents {
			if !subsiteGeminiTextParts(content.Parts) {
				return false
			}
		}
		return true
	case *dto.GeminiEmbeddingRequest:
		return subsiteGeminiTextParts(req.Content.Parts)
	case *dto.GeminiBatchEmbeddingRequest:
		return !slices.ContainsFunc(req.Requests, func(item *dto.GeminiEmbeddingRequest) bool {
			return item == nil || !subsiteGeminiTextParts(item.Content.Parts)
		})
	}
	return false
}

func subsiteGeminiTextParts(parts []dto.GeminiPart) bool {
	return !slices.ContainsFunc(parts, func(part dto.GeminiPart) bool {
		return part.InlineData != nil || part.FileData != nil || part.ExecutableCode != nil ||
			part.CodeExecutionResult != nil || part.FunctionResponse != nil && len(part.FunctionResponse.Parts) != 0
	})
}
