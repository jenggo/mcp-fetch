package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-fetch/internal/fetcher"
)

// Server wraps the MCP server and fetcher
type Server struct {
	mcpServer *server.MCPServer
	fetcher   *fetcher.Fetcher
}

// New creates a new MCP server instance
func New() (*Server, error) {
	mcpServer := server.NewMCPServer(
		"mcp-fetch",
		"0.1.0",
		server.WithToolCapabilities(true),
	)

	serverInstance := &Server{
		mcpServer: mcpServer,
		fetcher:   fetcher.New(),
	}

	// Register tools
	serverInstance.registerTools()

	return serverInstance, nil
}

// registerTools sets up all the fetch tools
func (s *Server) registerTools() {
	// fetch_html tool
	s.mcpServer.AddTool(mcp.NewTool("fetch_html",
		mcp.WithDescription("Fetch a website and return the content as HTML. By default, strips <script> and <style> blocks. Set raw=true to get unmodified HTML."),
		mcp.WithString("url",
			mcp.Description("URL of the website to fetch"),
			mcp.Required(),
		),
		mcp.WithObject("headers",
			mcp.Description("Optional headers to include in the request"),
		),
		mcp.WithNumber("max_length",
			mcp.Description("Maximum number of characters to return (default: 5000)"),
		),
		mcp.WithNumber("start_index",
			mcp.Description("Start content from this character index (default: 0)"),
		),
		mcp.WithBoolean("raw",
			mcp.Description("If true, returns the raw HTML including <script> and <style> blocks"),
		),
	), s.handleFetchHTML)

	// fetch_markdown tool
	s.mcpServer.AddTool(mcp.NewTool("fetch_markdown",
		mcp.WithDescription("Fetch a website and return the content as Markdown"),
		mcp.WithString("url",
			mcp.Description("URL of the website to fetch"),
			mcp.Required(),
		),
		mcp.WithObject("headers",
			mcp.Description("Optional headers to include in the request"),
		),
		mcp.WithNumber("max_length",
			mcp.Description("Maximum number of characters to return (default: 5000)"),
		),
		mcp.WithNumber("start_index",
			mcp.Description("Start content from this character index (default: 0)"),
		),
	), s.handleFetchMarkdown)

	// fetch tool (defaults to fetch_markdown)
	s.mcpServer.AddTool(mcp.NewTool("fetch",
		mcp.WithDescription("Fetch a website and return the content as Markdown (default)"),
		mcp.WithString("url",
			mcp.Description("URL of the website to fetch"),
			mcp.Required(),
		),
		mcp.WithObject("headers",
			mcp.Description("Optional headers to include in the request"),
		),
		mcp.WithNumber("max_length",
			mcp.Description("Maximum number of characters to return (default: 5000)"),
		),
		mcp.WithNumber("start_index",
			mcp.Description("Start content from this character index (default: 0)"),
		),
	), s.handleFetchMarkdown)

	// fetch_txt tool
	s.mcpServer.AddTool(mcp.NewTool("fetch_txt",
		mcp.WithDescription("Fetch a website, return the content as plain text (no HTML)"),
		mcp.WithString("url",
			mcp.Description("URL of the website to fetch"),
			mcp.Required(),
		),
		mcp.WithObject("headers",
			mcp.Description("Optional headers to include in the request"),
		),
		mcp.WithNumber("max_length",
			mcp.Description("Maximum number of characters to return (default: 5000)"),
		),
		mcp.WithNumber("start_index",
			mcp.Description("Start content from this character index (default: 0)"),
		),
	), s.handleFetchTXT)

	// fetch_json tool
	s.mcpServer.AddTool(mcp.NewTool("fetch_json",
		mcp.WithDescription("Fetch a JSON file from a URL"),
		mcp.WithString("url",
			mcp.Description("URL of the JSON to fetch"),
			mcp.Required(),
		),
		mcp.WithObject("headers",
			mcp.Description("Optional headers to include in the request"),
		),
		mcp.WithNumber("max_length",
			mcp.Description("Maximum number of characters to return (default: 5000)"),
		),
		mcp.WithNumber("start_index",
			mcp.Description("Start content from this character index (default: 0)"),
		),
	), s.handleFetchJSON)
}

// parseRequestPayload converts the raw arguments to RequestPayload struct
func (s *Server) parseRequestPayload(request mcp.CallToolRequest) *fetcher.RequestPayload {
	args := request.GetArguments()

	payload := &fetcher.RequestPayload{
		URL: request.GetString("url", ""),
	}

	// Parse headers if present
	if headersRaw, exists := args["headers"]; exists {
		if headersMap, ok := headersRaw.(map[string]any); ok {
			payload.Headers = make(map[string]string)
			for k, v := range headersMap {
				if strVal, ok := v.(string); ok {
					payload.Headers[k] = strVal
				}
			}
		}
	}

	// Parse max_length if present
	if maxLenRaw, exists := args["max_length"]; exists {
		if maxLen, ok := maxLenRaw.(float64); ok && maxLen > 0 {
			maxLenInt := int(maxLen)
			payload.MaxLength = &maxLenInt
		}
	}

	// Parse start_index if present
	if startIdxRaw, exists := args["start_index"]; exists {
		if startIdx, ok := startIdxRaw.(float64); ok && startIdx >= 0 {
			startIdxInt := int(startIdx)
			payload.StartIndex = &startIdxInt
		}
	}

	// Parse raw param if present
	if rawVal, exists := args["raw"]; exists {
		if rawBool, ok := rawVal.(bool); ok {
			payload.Raw = &rawBool
		}
	}

	return payload
}

// handleFetchHTML handles fetch_html tool calls
func (s *Server) handleFetchHTML(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	payload := s.parseRequestPayload(request)

	response := s.fetcher.HTML(payload)
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: response.Content[0].Text,
			},
		},
	}, nil
}

// handleFetchJSON handles fetch_json tool calls
func (s *Server) handleFetchJSON(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	payload := s.parseRequestPayload(request)

	response := s.fetcher.JSON(payload)
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: response.Content[0].Text,
			},
		},
	}, nil
}

// handleFetchTXT handles fetch_txt tool calls
func (s *Server) handleFetchTXT(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	payload := s.parseRequestPayload(request)

	response := s.fetcher.TXT(payload)
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: response.Content[0].Text,
			},
		},
	}, nil
}

// handleFetchMarkdown handles fetch_markdown tool calls
func (s *Server) handleFetchMarkdown(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	payload := s.parseRequestPayload(request)

	response := s.fetcher.Markdown(payload)
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: response.Content[0].Text,
			},
		},
	}, nil
}

// Run starts the MCP server in STDIO mode
// Run starts the MCP server in STDIO mode
func (s *Server) Run(ctx context.Context) error {
	return server.ServeStdio(s.mcpServer)
}

// Custom HTTP handler for MCP fetch server
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Only accept POST requests to /call
	if r.Method != http.MethodPost || r.URL.Path != "/call" {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}

	// Parse tool call request
	var req mcp.CallToolRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Dispatch to the correct handler
	var result *mcp.CallToolResult
	var err error
	toolName := req.GetString("tool", "")
	switch toolName {
	case "fetch_html":
		result, err = s.handleFetchHTML(r.Context(), req)
	case "fetch_markdown":
		result, err = s.handleFetchMarkdown(r.Context(), req)
	case "fetch_txt":
		result, err = s.handleFetchTXT(r.Context(), req)
	case "fetch_json":
		result, err = s.handleFetchJSON(r.Context(), req)
	case "fetch":
		result, err = s.handleFetchMarkdown(r.Context(), req)
	default:
		http.Error(w, "Unknown tool", http.StatusNotFound)
		return
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
