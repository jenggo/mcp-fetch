package fetcher

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/goccy/go-json"

	"github.com/enetx/surf"

	html2md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/go-shiori/go-readability"
	"golang.org/x/net/html/charset"
)

// Fetcher provides methods for fetching web content in various formats
type Fetcher struct {
	client      *http.Client
	logFilePath string
	maxLogSize  int64
	// adblock/blocking moved into its own Blocker (sanitize.go)
	blocker *Blocker
}

// New creates a new Fetcher instance
func New() *Fetcher {
	// Build a Surf client and convert to the standard *http.Client.
	// Configure impersonation to behave like Chrome, enable session (cookie jar),
	// enable HTTP/3 and use singleton connection pooling for reuse.
	stdClient := surf.NewClient().
		Builder().
		Impersonate().Chrome().
		Session().
		HTTP3().
		Singleton().
		Timeout(30 * time.Second).
		Build().
		Std()

	// Initialize Fetcher and set up Blocker (adblock logic moved to sanitize.go)
	f := &Fetcher{
		client:      stdClient,
		logFilePath: "/tmp/mcp-fetch.log",
		maxLogSize:  10 * 1024 * 1024, // 10MB
		// Blocker is constructed from environment or configuration in sanitize.go
		blocker: NewBlockerFromEnv(),
	}

	return f
}

// applyLengthLimits applies max_length and start_index limitations to text
func (f *Fetcher) applyLengthLimits(text string, maxLength, startIndex int) string {
	if startIndex >= len(text) {
		return ""
	}

	end := startIndex + maxLength
	end = min(end, len(text))

	return text[startIndex:end]
}

// min returns the smaller of two ints.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// fetch performs the HTTP request with security checks
func (f *Fetcher) fetch(payload *RequestPayload) (*http.Response, error) {
	// Check URL safety first
	if err := CheckURLSafety(payload.URL); err != nil {
		f.logf("SECURITY BLOCKED: url=%s error=%v", payload.URL, err)
		return nil, err
	}

	// Parse URL to inspect hostname for adblock
	u, err := url.Parse(payload.URL)
	if err != nil {
		f.logf("REQUEST ERROR (parse): url=%s error=%v", payload.URL, err)
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	hostname := u.Hostname()
	// Enforce adblock before making network request using Blocker
	if f.blocker != nil && f.blocker.IsBlocked(hostname) {
		f.logf("BLOCKED HOST (pre-fetch): url=%s host=%s", payload.URL, hostname)
		return nil, fmt.Errorf("blocked host: %s", hostname)
	}

	req, err := http.NewRequest("GET", payload.URL, nil)
	if err != nil {
		f.logf("REQUEST ERROR: url=%s error=%v", payload.URL, err)
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set default User-Agent
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	// Add custom headers
	for key, value := range payload.Headers {
		req.Header.Set(key, value)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		f.logf("FETCH ERROR: url=%s error=%v", payload.URL, err)
		return nil, fmt.Errorf("failed to fetch %s: %w", payload.URL, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		f.logf("HTTP ERROR: url=%s status=%d", payload.URL, resp.StatusCode)
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP error: %d", resp.StatusCode)
	}

	f.logf("FETCH SUCCESS: url=%s status=%d", payload.URL, resp.StatusCode)
	return resp, nil
}

// HTML fetches a website and returns the content as HTML
func (f *Fetcher) HTML(payload *RequestPayload) *ToolResponse {
	resp, err := f.fetch(payload)
	if err != nil {
		f.logf("HTML ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(err.Error())
	}
	defer resp.Body.Close()

	// Decode body to UTF-8 based on Content-Type when possible
	reader, err := charset.NewReader(resp.Body, resp.Header.Get("Content-Type"))
	if err != nil {
		// fallback to raw body
		reader = resp.Body
	}

	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		f.logf("HTML PARSE ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to parse HTML: %v", err))
	}

	// If raw param is not true, strip <script> and <style> blocks
	raw := payload.Raw != nil && *payload.Raw
	if !raw {
		doc.Find("script").Remove()
		doc.Find("style").Remove()
	}

	// Sanitize document (remove ad nodes and resources that match blocklists) using Blocker
	if f.blocker != nil {
		f.blocker.SanitizeDocument(doc)
	}

	html, err := doc.Html()
	if err != nil {
		f.logf("HTML EXTRACT ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to extract HTML: %v", err))
	}

	// Apply length limits
	html = f.applyLengthLimits(html, payload.GetMaxLength(), payload.GetStartIndex())

	f.logf("HTML SUCCESS: url=%s raw=%v length=%d", payload.URL, raw, len(html))
	return NewSuccessResponse(html)
}

// JSON fetches a JSON file from a URL
func (f *Fetcher) JSON(payload *RequestPayload) *ToolResponse {
	resp, err := f.fetch(payload)
	if err != nil {
		f.logf("JSON ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(err.Error())
	}
	defer resp.Body.Close()

	var jsonData any
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(&jsonData); err != nil {
		f.logf("JSON PARSE ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to parse JSON: %v", err))
	}

	jsonBytes, err := json.Marshal(jsonData)
	if err != nil {
		f.logf("JSON SERIALIZE ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to serialize JSON: %v", err))
	}

	jsonString := string(jsonBytes)

	// Apply length limits
	jsonString = f.applyLengthLimits(jsonString, payload.GetMaxLength(), payload.GetStartIndex())

	f.logf("JSON SUCCESS: url=%s length=%d", payload.URL, len(jsonString))
	return NewSuccessResponse(jsonString)
}

// TXT fetches a website and returns the content as plain text (no HTML)
func (f *Fetcher) TXT(payload *RequestPayload) *ToolResponse {
	resp, err := f.fetch(payload)
	if err != nil {
		f.logf("TXT ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(err.Error())
	}
	defer resp.Body.Close()

	// Decode body to UTF-8 based on Content-Type when possible
	reader, err := charset.NewReader(resp.Body, resp.Header.Get("Content-Type"))
	if err != nil {
		// fallback to raw body
		reader = resp.Body
	}

	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		f.logf("TXT PARSE ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to parse HTML: %v", err))
	}

	// If raw param is not true, strip <script> and <style> blocks
	raw := payload.Raw != nil && *payload.Raw
	if !raw {
		doc.Find("script").Remove()
		doc.Find("style").Remove()
	}

	// Sanitize document (remove ad nodes and resources that match blocklists) using Blocker
	if f.blocker != nil {
		f.blocker.SanitizeDocument(doc)
	}

	// Extract text content
	text := doc.Find("body").Text()

	// Normalize whitespace (replace multiple whitespace with single space and trim)
	re := regexp.MustCompile(`\s+`)
	normalizedText := strings.TrimSpace(re.ReplaceAllString(text, " "))

	// Apply length limits
	normalizedText = f.applyLengthLimits(normalizedText, payload.GetMaxLength(), payload.GetStartIndex())

	f.logf("TXT SUCCESS: url=%s length=%d", payload.URL, len(normalizedText))
	return NewSuccessResponse(normalizedText)
}

// Markdown fetches a website and returns the content as Markdown
// Improvements:
// - decode non-UTF8 pages to UTF-8 using charset.NewReader
// - use readability to extract main article content when available
// - resolve relative URLs for <img> and <a> to absolute URLs
// - convert HTML to Markdown using html-to-markdown library
func (f *Fetcher) Markdown(payload *RequestPayload) *ToolResponse {
	resp, err := f.fetch(payload)
	if err != nil {
		f.logf("MARKDOWN ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(err.Error())
	}
	defer resp.Body.Close()

	// Decode body to UTF-8 using Content-Type charset when possible.
	var reader io.Reader
	reader, err = charset.NewReader(resp.Body, resp.Header.Get("Content-Type"))
	if err != nil {
		// Fallback to raw body if charset conversion fails
		reader = resp.Body
	}

	// Read the HTML
	htmlBytes, err := io.ReadAll(reader)
	if err != nil {
		f.logf("MARKDOWN READ ERROR: url=%s error=%v", payload.URL, err)
		return NewErrorResponse(fmt.Sprintf("failed to read HTML: %v", err))
	}
	htmlStr := string(htmlBytes)

	// Remove <script> and <style> blocks unless raw is true
	raw := payload.Raw != nil && *payload.Raw
	if !raw {
		htmlStr = stripScriptsAndStyles(htmlStr)
	}

	// Try readability extraction to get the main article content (if available).
	// Use resp.Request.URL as base for resolving links later.
	if resp.Request != nil && resp.Request.URL != nil {
		if article, rerr := readability.FromReader(strings.NewReader(htmlStr), resp.Request.URL); rerr == nil {
			if strings.TrimSpace(article.Content) != "" {
				htmlStr = article.Content
			}
		}
	}

	// Resolve relative URLs (images and anchors) to absolute URLs so markdown links/images are usable.
	{
		if doc, derr := goquery.NewDocumentFromReader(strings.NewReader(htmlStr)); derr == nil {
			if resp.Request != nil && resp.Request.URL != nil {
				base := resp.Request.URL
				// images
				doc.Find("img").Each(func(i int, s *goquery.Selection) {
					if src, ok := s.Attr("src"); ok && strings.TrimSpace(src) != "" {
						if u, perr := url.Parse(strings.TrimSpace(src)); perr == nil {
							if !u.IsAbs() {
								abs := base.ResolveReference(u)
								s.SetAttr("src", abs.String())
							}
						}
					}
				})
				// anchors
				doc.Find("a").Each(func(i int, s *goquery.Selection) {
					if href, ok := s.Attr("href"); ok && strings.TrimSpace(href) != "" {
						if u, perr := url.Parse(strings.TrimSpace(href)); perr == nil {
							if !u.IsAbs() {
								abs := base.ResolveReference(u)
								s.SetAttr("href", abs.String())
							}
						}
					}
				})
				// sanitize ad elements and blocked resources before conversion using Blocker
				if f.blocker != nil {
					f.blocker.SanitizeDocument(doc)
				}
				// regenerate htmlStr from the modified doc
				if newHTML, herr := doc.Html(); herr == nil {
					htmlStr = newHTML
				}
			}
		}
	}

	// Convert HTML to Markdown using html-to-markdown library.
	// If conversion fails, fall back to a conservative goquery-based text extraction.
	var markdownStr string
	{
		converter := html2md.NewConverter("", true, nil)
		if md, merr := converter.ConvertString(htmlStr); merr == nil && strings.TrimSpace(md) != "" {
			markdownStr = md
		} else {
			// Fallback: basic extraction similar to previous behavior
			if doc, derr := goquery.NewDocumentFromReader(strings.NewReader(htmlStr)); derr == nil {
				var sb strings.Builder
				doc.Find("h1, h2, h3, h4, h5, h6").Each(func(i int, s *goquery.Selection) {
					tag := goquery.NodeName(s)
					level := 1
					switch tag {
					case "h1":
						level = 1
					case "h2":
						level = 2
					case "h3":
						level = 3
					case "h4":
						level = 4
					case "h5":
						level = 5
					case "h6":
						level = 6
					}
					sb.WriteString(strings.Repeat("#", level) + " " + strings.TrimSpace(s.Text()) + "\n\n")
				})

				doc.Find("p").Each(func(i int, s *goquery.Selection) {
					sb.WriteString(strings.TrimSpace(s.Text()) + "\n\n")
				})

				doc.Find("ul").Each(func(i int, s *goquery.Selection) {
					s.Find("li").Each(func(j int, li *goquery.Selection) {
						sb.WriteString("- " + strings.TrimSpace(li.Text()) + "\n")
					})
					sb.WriteString("\n")
				})

				doc.Find("ol").Each(func(i int, s *goquery.Selection) {
					s.Find("li").Each(func(j int, li *goquery.Selection) {
						sb.WriteString(fmt.Sprintf("%d. %s\n", j+1, strings.TrimSpace(li.Text())))
					})
					sb.WriteString("\n")
				})

				// Fallback to body text if no Markdown structure found
				if sb.Len() == 0 {
					sb.WriteString(strings.TrimSpace(doc.Find("body").Text()))
				}
				markdownStr = sb.String()
			} else {
				// As a last resort, use raw HTML stripped of scripts/styles and plain text fallback.
				markdownStr = strings.TrimSpace(stripTags(htmlStr))
			}
		}
	}

	// Apply length limits
	markdownStr = f.applyLengthLimits(markdownStr, payload.GetMaxLength(), payload.GetStartIndex())

	f.logf("MARKDOWN SUCCESS: url=%s length=%d", payload.URL, len(markdownStr))
	return NewSuccessResponse(markdownStr)
}

// stripTags is a tiny helper fallback to remove tags when everything else fails.
// It is conservative and intended only as a last-resort fallback.
func stripTags(html string) string {
	re := regexp.MustCompile(`(?s)<[^>]*>`)
	return strings.TrimSpace(re.ReplaceAllString(html, ""))
}

// logf writes a log entry to /tmp/mcp-fetch.log, truncating if file exceeds maxLogSize
func (f *Fetcher) logf(format string, args ...any) {
	entry := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
	file, err := openLogFile(f.logFilePath, f.maxLogSize)
	if err != nil {
		return
	}
	defer file.Close()

	if _, err := file.WriteString(entry); err != nil {
		fmt.Println(err)
	}
}

// openLogFile opens the log file for appending, truncating if size exceeds maxLogSize
func openLogFile(path string, maxSize int64) (*os.File, error) {
	// Check file size
	info, err := os.Stat(path)
	if err == nil && info.Size() > maxSize {
		// Truncate file if too large
		return os.OpenFile(path, os.O_WRONLY|os.O_TRUNC|os.O_CREATE|os.O_APPEND, 0o644)
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
}

// stripScriptsAndStyles removes <script> and <style> blocks from HTML string
func stripScriptsAndStyles(html string) string {
	reScript := regexp.MustCompile(`(?is)<script.*?>.*?</script>`)
	reStyle := regexp.MustCompile(`(?is)<style.*?>.*?</style>`)
	html = reScript.ReplaceAllString(html, "")
	html = reStyle.ReplaceAllString(html, "")
	return html
}
