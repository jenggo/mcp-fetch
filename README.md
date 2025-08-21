# MCP Fetch Server

![Go Version](https://img.shields.io/badge/go-1.24.6-blue.svg)
![License](https://img.shields.io/badge/license-MIT-green.svg)

A Golang implementation of an MCP (Model Context Protocol) fetch server that provides web content fetching capabilities in various formats including HTML, JSON, plain text, and Markdown.

This is a Go port of the original [fetch-mcp](https://github.com/zcaceres/fetch-mcp) TypeScript implementation, built using the [mcp-go](https://github.com/mark3labs/mcp-go) library.

## Features

- **Multiple Content Formats**: Fetch web content as HTML, JSON, plain text, or Markdown
- **Security First**: Built-in protection against accessing private/local IP addresses and localhost domains
- **Content Pagination**: Support for `max_length` and `start_index` parameters to control output size
- **Custom Headers**: Support for custom HTTP headers in requests
- **Modern Go**: Uses latest Go practices and the `github.com/goccy/go-json` library
- **Markdown Conversion**: Converts HTML to Markdown using a custom Go implementation for robust output
- **Agentic Output**: Returns readable, agent-friendly content for all fetch tools
- **MCP Compliant**: Fully compatible with the Model Context Protocol specification

## Components

### Tools

- **fetch_html**
  - Fetch a website and return the content as HTML (strips `<script>` and `<style>` by default, use `raw: true` for unmodified HTML)
  - Input:
    - `url` (string, required): URL of the website to fetch
    - `headers` (object, optional): Custom headers to include in the request
    - `max_length` (number, optional): Maximum number of characters to return (default: 5000)
    - `start_index` (number, optional): Start content from this character index (default: 0)
    - `raw` (bool, optional): If true, returns unmodified HTML including scripts/styles

- **fetch_json**
  - Fetch a JSON file from a URL and return parsed content
  - Input: Same parameters as `fetch_html`

- **fetch_txt**
  - Fetch a website and return content as plain text (HTML tags removed, whitespace normalized)
  - Input: Same parameters as `fetch_html`

- **fetch_markdown**
  - Fetch a website and convert HTML content to Markdown format (headings, paragraphs, lists, readable agentic output)
  - Input: Same parameters as `fetch_html`

- **fetch**
  - Alias for `fetch_markdown` (default agentic output)

## Getting Started

### Prerequisites

- Go 1.24.6 or later
- [mcptools](https://github.com/f/mcptools) for testing (optional)

### Installation

1. Clone or create the project:
```bash
mkdir mcp-fetch
cd mcp-fetch
```

2. Initialize Go module and install dependencies:
```bash
go mod init mcp-fetch
go mod tidy
```

3. Build the server:
```bash
go build
```

### Usage

#### Running the Server

To start the MCP fetch server on stdio:
```bash
./mcp-fetch
```

#### Testing with mcptools

List available tools:
```bash
mcptools tools ./mcp-fetch
```

Fetch HTML content:
```bash
mcptools call fetch_html --params '{"url":"https://example.com"}' ./mcp-fetch
```

Fetch raw HTML (including scripts/styles):
```bash
mcptools call fetch_html --params '{"url":"https://example.com","raw":true}' ./mcp-fetch
```

Fetch content as plain text with length limit:
```bash
mcptools call fetch_txt --params '{"url":"https://example.com","max_length":500}' ./mcp-fetch
```

Fetch JSON with custom headers:
```bash
mcptools call fetch_json --params '{"url":"https://api.example.com/data","headers":{"Authorization":"Bearer token"}}' ./mcp-fetch
```

Fetch content as Markdown starting from specific position:
```bash
mcptools call fetch_markdown --params '{"url":"https://example.com","start_index":100,"max_length":1000}' ./mcp-fetch
```

Fetch agentic Markdown (default):
```bash
mcptools call fetch --params '{"url":"https://example.com"}' ./mcp-fetch
```

#### Integration with Desktop Apps

To integrate with a desktop app that supports MCP, add the following to your app's server configuration:

```json
{
  "mcpServers": {
    "fetch": {
      "command": "./path/to/mcp-fetch"
    }
  }
}
```

## Security Features

The server includes built-in security protections:

- **Private IP Protection**: Automatically blocks requests to private IP addresses (127.0.0.1, 192.168.x.x, 10.x.x.x, etc.)
- **Localhost Protection**: Prevents access to localhost and .localhost domains
- **DNS Resolution Check**: Validates that hostnames don't resolve to private IPs
- **Agentic Safety**: All fetch tools sanitize output and never execute scripts/styles

Example of blocked request:
```bash
mcptools call fetch_txt --params '{"url":"http://localhost:8080"}' ./mcp-fetch
# Returns: "fetcher blocked an attempt to fetch a private IP..."
```

## Development

### Project Structure

```
mcp-fetch/
├── main.go                    # Entry point
├── internal/
│   ├── fetcher/
│   │   ├── fetcher.go        # Core fetching logic
│   │   ├── types.go          # Request/response types
│   │   └── security.go       # Security validation
│   └── server/
│       └── server.go         # MCP server setup
├── go.mod                    # Go module definition
└── README.md                 # This file
```

### Building

```bash
# Build for current platform
go build

# Build with race detection (for testing)
go build -race

# Cross-compile for Linux
GOOS=linux GOARCH=amd64 go build
```

### Linting

This project follows standard Go practices. Run the linter:

```bash
golangci-lint run
```

### Testing

Run a quick test of all tools:

```bash
# Test all fetch functions
mcptools call fetch_html --params '{"url":"https://example.com"}' ./mcp-fetch
mcptools call fetch_html --params '{"url":"https://example.com","raw":true}' ./mcp-fetch
mcptools call fetch_txt --params '{"url":"https://example.com"}' ./mcp-fetch  
mcptools call fetch_json --params '{"url":"https://httpbin.org/json"}' ./mcp-fetch
mcptools call fetch_markdown --params '{"url":"https://example.com"}' ./mcp-fetch
mcptools call fetch --params '{"url":"https://example.com"}' ./mcp-fetch
```

## Dependencies

- **[github.com/mark3labs/mcp-go](https://github.com/mark3labs/mcp-go)**: MCP protocol implementation
- **[github.com/PuerkitoBio/goquery](https://github.com/PuerkitoBio/goquery)**: HTML parsing and manipulation
- **[github.com/goccy/go-json](https://github.com/goccy/go-json)**: High-performance JSON library

## Comparison with Original

This Go implementation provides the same functionality as the original TypeScript version:

| Feature | TypeScript (Original) | Go (This Implementation) |
|---------|----------------------|-------------------------|
| fetch_html | ✅ | ✅ |
| fetch_json | ✅ | ✅ |
| fetch_txt | ✅ | ✅ |
| fetch_markdown | ✅ | ✅ |
| Private IP protection | ✅ | ✅ |
| Custom headers | ✅ | ✅ |
| Content pagination | ✅ | ✅ |
| Performance | Good | Excellent |
| Memory usage | Higher | Lower |
| Binary size | N/A (requires Node.js) | Single binary |

## Performance

The Go implementation offers several advantages:

- **Single Binary**: No runtime dependencies
- **Lower Memory Usage**: More efficient memory management
- **Better Concurrency**: Go's goroutines handle concurrent requests efficiently
- **Faster Startup**: No JavaScript runtime initialization overhead
- **Agentic Output**: Returns readable, agent-friendly content for all fetch tools

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## Acknowledgments

- Original [fetch-mcp](https://github.com/zcaceres/fetch-mcp) TypeScript implementation
- [mcp-go](https://github.com/mark3labs/mcp-go) library for MCP protocol support
- [mcptools](https://github.com/f/mcptools) for testing and CLI interaction