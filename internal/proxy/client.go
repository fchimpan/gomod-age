package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"
)

const defaultBaseURL = "https://proxy.golang.org"

// resolveBaseURL returns the first usable proxy URL from GOPROXY,
// falling back to the default proxy.
func ResolveBaseURL() string {
	goproxy := os.Getenv("GOPROXY")
	if goproxy == "" {
		return defaultBaseURL
	}
	// GOPROXY is comma or pipe separated; use the first entry
	for _, entry := range strings.FieldsFunc(goproxy, func(r rune) bool {
		return r == ',' || r == '|'
	}) {
		entry = strings.TrimSpace(entry)
		if entry == "direct" || entry == "off" {
			continue
		}
		if entry != "" {
			return strings.TrimRight(entry, "/")
		}
	}
	return defaultBaseURL
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type Option func(*Client)

func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		c.httpClient = hc
	}
}

func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL:    ResolveBaseURL(),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

type versionInfo struct {
	Version string    `json:"Version"`
	Time    time.Time `json:"Time"`
}

// GetVersionTime queries the Go module proxy for the publish time of a module version.
func (c *Client) GetVersionTime(ctx context.Context, modulePath, version string) (time.Time, error) {
	encoded := encodePath(modulePath)
	encodedVersion := encodePath(version)
	url := fmt.Sprintf("%s/%s/@v/%s.info", c.baseURL, encoded, encodedVersion)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("creating request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("querying proxy: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return time.Time{}, fmt.Errorf("proxy returned %s for %s@%s", resp.Status, modulePath, version)
	}

	var info versionInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return time.Time{}, fmt.Errorf("decoding response: %w", err)
	}

	return info.Time, nil
}

// encodePath encodes a module path or version for use in proxy URLs.
// Uppercase letters are replaced with '!' followed by the lowercase letter.
func encodePath(path string) string {
	var b strings.Builder
	for _, r := range path {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
