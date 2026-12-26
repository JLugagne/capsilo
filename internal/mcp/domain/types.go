// Package domain defines the MCP context's actor, tool/resource descriptors,
// errors, and anti-corruption port definitions.
package domain

import "encoding/json"

type Actor struct {
	UserID      string
	Email       string
	DisplayName string
	Groups      []string
	AuthMethod  string
}

type ToolDefinition struct {
	Name         string           `json:"name"`
	Title        string           `json:"title,omitempty"`
	Description  string           `json:"description"`
	InputSchema  map[string]any   `json:"inputSchema"`
	OutputSchema map[string]any   `json:"outputSchema,omitempty"`
	Annotations  *ToolAnnotations `json:"annotations,omitempty"`
}

// ToolAnnotations carries the optional MCP behaviour hints of a tool; nil hints are omitted.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool  `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

type ResourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MIMEType    string `json:"mimeType"`
}

type ResourceContent struct {
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType"`
	Text     string `json:"text"`
}

type ToolResult struct {
	Content           []ContentItem `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// JSONResult returns v as compact JSON text and, when v serializes to a JSON object, as structuredContent.
func JSONResult(v any) ToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return ErrorResult(err.Error())
	}
	res := ToolResult{Content: []ContentItem{{Type: "text", Text: string(b)}}}
	if len(b) > 0 && b[0] == '{' {
		res.StructuredContent = json.RawMessage(b)
	}
	return res
}

func ErrorResult(msg string) ToolResult {
	return ToolResult{
		Content: []ContentItem{{Type: "text", Text: msg}},
		IsError: true,
	}
}

type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Code != "" {
		return e.Code + ": " + e.Message
	}
	return e.Message
}

// NewError creates a client-safe MCP domain error. An empty code formats as Message alone.
func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }

// ErrInternal is returned to clients for unexpected internal failures.
var ErrInternal = NewError("INTERNAL", "internal server error")

type Limits struct {
	MaxFileSizeBytes    int64 `json:"max_file_size_bytes"`
	MaxVersionSizeBytes int64 `json:"max_version_size_bytes"`
	DefaultDocDBBytes   int64 `json:"default_docdb_max_size_bytes"`
	HardDocDBBytes      int64 `json:"hard_docdb_max_size_bytes"`
}
