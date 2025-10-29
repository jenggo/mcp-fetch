package fetcher

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// Blocker implements a lightweight suffix-trie (domain-label trie) for fast
// host blocking lookups and manages hostlist download/refresh and DOM sanitization.
//
// Behavior:
//   - Hostlist URLs (or local file URLs with file://) are downloaded to baseDir
//     with deterministic filenames derived from SHA1(url).
//   - Files are re-checked hourly and re-downloaded if older than 24h.
//   - Lookups are O(L) by number of label parts in the hostname (fast).
//   - Matching semantics: if domain `example.com` is in the list, any host whose
//     suffix equals `example.com` is considered blocked (e.g. `a.example.com`).
type Blocker struct {
	baseDir string

	// configured source URLs (same order as paths)
	sources []string
	paths   []string

	// trie root for reversed domain labels
	root *trieNode

	// concurrency
	mu sync.RWMutex

	// control refresher lifecycle
	refreshInterval time.Duration
	refreshAge      time.Duration
	stopCh          chan struct{}

	// heuristics regex for ad-like URLs (simple, optional)
	heuristic *regexp.Regexp

	// http client for downloads
	httpClient *http.Client
}

type trieNode struct {
	children map[string]*trieNode
	terminal bool // marks a domain that should block (e.g., example.com)
}

func newTrieNode() *trieNode {
	return &trieNode{
		children: make(map[string]*trieNode),
		terminal: false,
	}
}

// NewBlocker creates and starts a blocker that will manage the provided source URLs.
// baseDir is where downloaded host files are stored (must be writable).
// It attempts an initial download/load synchronously, then starts a background refresher.
func NewBlocker(baseDir string, sourceURLs []string) *Blocker {
	b := &Blocker{
		baseDir:         baseDir,
		sources:         append([]string{}, sourceURLs...),
		paths:           make([]string, 0, len(sourceURLs)),
		root:            newTrieNode(),
		refreshInterval: 1 * time.Hour,
		refreshAge:      24 * time.Hour,
		stopCh:          make(chan struct{}),
		heuristic:       regexp.MustCompile(`(?i)(?:\b|[_./-])(ads?|doubleclick|adservice|adserver|advert|track(er)?|analytics)\b`),
		httpClient:      &http.Client{Timeout: 15 * time.Second},
	}

	// ensure base dir exists
	_ = os.MkdirAll(baseDir, 0o755)

	// allocate deterministic filenames and try initial download/load
	for _, src := range b.sources {
		name := sha1Filename(src)
		dst := filepath.Join(baseDir, name)
		b.paths = append(b.paths, dst)
		// best-effort download (ignore errors here, loader will skip missing files)
		_ = b.downloadTo(dst, src)
	}

	// load whatever is available on disk
	b.reloadFromPaths()

	// start refresher goroutine
	go b.refresher()

	return b
}

// NewBlockerFromEnv constructs a blocker from environment variables:
// WITH_ADBLOCK (true/1/yes) and URL_ADBLOCK (comma-separated).
// Returns nil if not enabled or no URLs provided.
func NewBlockerFromEnv() *Blocker {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("WITH_ADBLOCK")))
	if v != "1" && v != "true" && v != "yes" {
		return nil
	}
	urlsEnv := strings.TrimSpace(os.Getenv("URL_ADBLOCK"))
	if urlsEnv == "" {
		return nil
	}
	parts := strings.Split(urlsEnv, ",")
	var urls []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			urls = append(urls, p)
		}
	}
	if len(urls) == 0 {
		return nil
	}
	// store in /tmp by default
	return NewBlocker("/tmp", urls)
}

// Stop stops background refresher (best-effort).
func (b *Blocker) Stop() {
	close(b.stopCh)
}

// IsBlocked returns true if the provided host matches any blocked domain (suffix match).
// Input may contain a port; hostname extraction is expected by caller, but this function
// will also attempt to strip a port if present.
func (b *Blocker) IsBlocked(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return false
	}
	// strip port if present
	if i := strings.Index(host, ":"); i >= 0 {
		host = host[:i]
	}

	labels := strings.Split(host, ".")
	// traverse from rightmost label to leftmost
	b.mu.RLock()
	defer b.mu.RUnlock()

	node := b.root
	// walk labels from last to first
	for i := len(labels) - 1; i >= 0; i-- {
		part := labels[i]
		child, ok := node.children[part]
		if !ok {
			// no more matching suffix
			return false
		}
		node = child
		if node.terminal {
			return true
		}
	}
	// if we consumed all labels but didn't find terminal, check node.terminal already done
	return node.terminal
}

// SanitizeDocument removes common ad elements and removes nodes referencing blocked hosts.
// It mutates the given goquery.Document in-place.
func (b *Blocker) SanitizeDocument(doc *goquery.Document) {
	if doc == nil {
		return
	}

	// Remove common ad selectors first (broad stroke)
	selectors := []string{
		"iframe",
		"ins",
		".ad",
		".ads",
		".advertisement",
		"[id*='ad']",
		"[class*='ad-']",
		"[class*='ads']",
		"[data-ad]",
		".sponsored",
	}
	for _, sel := range selectors {
		doc.Find(sel).Each(func(i int, s *goquery.Selection) {
			s.Remove()
		})
	}

	// Remove or blank elements whose resources point to blocked hosts or match heuristics:
	// img[src], script[src], iframe[src], a[href], link[href], source[src], video[src]
	doc.Find("img[src], script[src], iframe[src], a[href], link[href], source[src], video[src]").Each(func(i int, s *goquery.Selection) {
		attr := "src"
		if _, ok := s.Attr("href"); ok {
			attr = "href"
		}
		v, _ := s.Attr(attr)
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}

		// heuristics: if URL contains ad-ish substrings, remove it
		if b.heuristic != nil && b.heuristic.MatchString(v) {
			s.Remove()
			return
		}

		// parse and examine hostname (ignore relative fragments)
		if parsed, err := url.Parse(v); err == nil {
			// if it's a relative URL without hostname, skip here (it will be handled by URL resolution upstream)
			if parsed.Hostname() != "" && b.IsBlocked(parsed.Hostname()) {
				s.Remove()
				return
			}
		}
	})

	// Additional cleaning: remove elements with inline event handlers that are ad/tracking related
	doc.Find("[onclick],[onload],[onmouseover]").Each(func(i int, s *goquery.Selection) {
		// remove inline handlers to be safe
		s.RemoveAttr("onclick")
		s.RemoveAttr("onload")
		s.RemoveAttr("onmouseover")
	})
}

// ------------------ internal helpers ------------------

// insertDomain inserts a normalized domain (example.com) into the trie.
// Domain should be lowercased and without leading/trailing whitespace.
// insertDomain removed: unused (previous helper for trie insertion)
//
// The Blocker now builds the trie from hostlist files during reloadFromPaths.
// This helper was removed to avoid unused code and keep the implementation focused.

// clearTrie resets in-memory trie
// clearTrie removed: unused
//
// Trie is rebuilt atomically in reloadFromPaths; explicit clear helper was unused.

// reloadFromPaths reloads the in-memory trie from files on disk (b.paths).
// It merges all domains found across files into the trie.
func (b *Blocker) reloadFromPaths() {
	tmpRoot := newTrieNode()
	any := false

	for _, p := range b.paths {
		f, err := os.Open(p)
		if err != nil {
			// skip missing/unreadable files
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.Fields(line)
			var domain string
			if len(parts) == 1 {
				domain = parts[0]
			} else {
				// hosts format: ip domain [alias...]
				domain = parts[1]
			}
			domain = strings.ToLower(strings.TrimSpace(domain))
			if domain == "" {
				continue
			}
			// strip common prefixes
			domain = strings.TrimPrefix(domain, "0.0.0.0 ")
			domain = strings.TrimPrefix(domain, "127.0.0.1 ")
			// if it's a URL, try to parse host
			if strings.Contains(domain, "/") {
				if u, err := url.Parse(domain); err == nil && u.Hostname() != "" {
					domain = u.Hostname()
				} else {
					// keep portion before slash
					if i := strings.Index(domain, "/"); i >= 0 {
						domain = domain[:i]
					}
				}
			}
			if domain == "" {
				continue
			}
			labels := strings.Split(domain, ".")
			node := tmpRoot
			for i := len(labels) - 1; i >= 0; i-- {
				part := labels[i]
				if part == "" {
					continue
				}
				c, ok := node.children[part]
				if !ok {
					c = newTrieNode()
					node.children[part] = c
				}
				node = c
			}
			node.terminal = true
			any = true
		}
		_ = f.Close()
	}

	if !any {
		// nothing to load
		return
	}

	// swap in new trie under lock
	b.mu.Lock()
	b.root = tmpRoot
	b.mu.Unlock()
}

// downloadTo downloads source (URL or file://) to destPath. Returns error if download failed.
func (b *Blocker) downloadTo(destPath, source string) error {
	// handle local files (file://)
	if strings.HasPrefix(strings.ToLower(source), "file://") {
		local := strings.TrimPrefix(source, "file://")
		in, err := os.Open(local)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(destPath)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	}

	// remote GET
	resp, err := b.httpClient.Get(source)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed: status %d", resp.StatusCode)
	}
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, resp.Body)
	return err
}

// refresher runs in background to refresh hostlist files and reload trie.
func (b *Blocker) refresher() {
	ticker := time.NewTicker(b.refreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-b.stopCh:
			return
		case <-ticker.C:
			// check paths age and re-download if stale or missing
			for i, src := range b.sources {
				if i >= len(b.paths) {
					continue
				}
				p := b.paths[i]
				need := false
				if info, err := os.Stat(p); err != nil || time.Since(info.ModTime()) > b.refreshAge {
					need = true
				}
				if need {
					_ = b.downloadTo(p, src)
				}
			}
			b.reloadFromPaths()
		}
	}
}

// sha1Filename returns a deterministic filename for a source URL.
func sha1Filename(src string) string {
	h := sha1.Sum([]byte(src))
	return "adblock_" + hex.EncodeToString(h[:]) + ".hosts"
}
