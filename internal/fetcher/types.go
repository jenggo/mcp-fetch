package fetcher

// RequestPayload represents the input parameters for fetch operations
type RequestPayload struct {
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers,omitempty"`
	MaxLength  *int              `json:"max_length,omitempty"`
	StartIndex *int              `json:"start_index,omitempty"`
	Raw        *bool             `json:"raw,omitempty"`
}

// Content represents a single content item in the response
type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ToolResponse represents the response structure for MCP tool calls
type ToolResponse struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError"`
}

// GetMaxLength returns the max_length value or default of 5000
func (r *RequestPayload) GetMaxLength() int {
	if r.MaxLength == nil {
		return 5000
	}
	return *r.MaxLength
}

// GetStartIndex returns the start_index value or default of 0
func (r *RequestPayload) GetStartIndex() int {
	if r.StartIndex == nil {
		return 0
	}
	return *r.StartIndex
}

// NewSuccessResponse creates a successful tool response
func NewSuccessResponse(text string) *ToolResponse {
	return &ToolResponse{
		Content: []Content{{Type: "text", Text: text}},
		IsError: false,
	}
}

// NewErrorResponse creates an error tool response
func NewErrorResponse(message string) *ToolResponse {
	return &ToolResponse{
		Content: []Content{{Type: "text", Text: message}},
		IsError: true,
	}
}
