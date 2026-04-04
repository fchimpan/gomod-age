package proxy_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fchimpan/gomod-age/internal/proxy"
)

func TestClient_GetVersionTime(t *testing.T) {
	publishTime := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/github.com/example/mod/@v/v1.2.3.info" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{Version: "v1.2.3", Time: publishTime})
	}))
	defer server.Close()

	client := proxy.NewClient(proxy.WithBaseURL(server.URL))
	got, err := client.GetVersionTime(context.Background(), "github.com/example/mod", "v1.2.3")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(publishTime) {
		t.Errorf("got %v, want %v", got, publishTime)
	}
}

func TestClient_GetVersionTime_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := proxy.NewClient(proxy.WithBaseURL(server.URL))
	_, err := client.GetVersionTime(context.Background(), "github.com/nonexistent/mod", "v0.0.1")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
}

func TestClient_GetVersionTime_UpperCaseModule(t *testing.T) {
	publishTime := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := "/github.com/!my!org/mod/@v/v1.0.0.info"
		if r.URL.Path != expected {
			t.Errorf("got path %q, want %q", r.URL.Path, expected)
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{Version: "v1.0.0", Time: publishTime})
	}))
	defer server.Close()

	client := proxy.NewClient(proxy.WithBaseURL(server.URL))
	got, err := client.GetVersionTime(context.Background(), "github.com/MyOrg/mod", "v1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(publishTime) {
		t.Errorf("got %v, want %v", got, publishTime)
	}
}

func TestClient_GetVersionTime_ContextCanceled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
	}))
	defer server.Close()

	client := proxy.NewClient(proxy.WithBaseURL(server.URL))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.GetVersionTime(ctx, "github.com/example/mod", "v1.0.0")
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
}

func TestClient_FallbackChain_CommaOn404(t *testing.T) {
	// First proxy returns 404, second has the module
	publishTime := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer first.Close()

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{Version: "v1.0.0", Time: publishTime})
	}))
	defer second.Close()

	t.Setenv("GOPROXY", first.URL+","+second.URL)
	client := proxy.NewClient()
	got, err := client.GetVersionTime(context.Background(), "github.com/example/mod", "v1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(publishTime) {
		t.Errorf("got %v, want %v", got, publishTime)
	}
}

func TestClient_FallbackChain_CommaStopsOn500(t *testing.T) {
	// Comma separator: 500 should NOT fall through
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer first.Close()

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("second proxy should not be called with comma separator on 500")
	}))
	defer second.Close()

	t.Setenv("GOPROXY", first.URL+","+second.URL)
	client := proxy.NewClient()
	_, err := client.GetVersionTime(context.Background(), "github.com/example/mod", "v1.0.0")
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
}

func TestClient_FallbackChain_PipeFallsThrough(t *testing.T) {
	// Pipe separator: any error falls through
	publishTime := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer first.Close()

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{Version: "v1.0.0", Time: publishTime})
	}))
	defer second.Close()

	t.Setenv("GOPROXY", first.URL+"|"+second.URL)
	client := proxy.NewClient()
	got, err := client.GetVersionTime(context.Background(), "github.com/example/mod", "v1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(publishTime) {
		t.Errorf("got %v, want %v", got, publishTime)
	}
}

func TestClient_FallbackChain_DirectSkipped(t *testing.T) {
	// "direct" entry should be skipped, fall through to next
	publishTime := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{Version: "v1.0.0", Time: publishTime})
	}))
	defer server.Close()

	t.Setenv("GOPROXY", "direct,"+server.URL)
	client := proxy.NewClient()
	got, err := client.GetVersionTime(context.Background(), "github.com/example/mod", "v1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(publishTime) {
		t.Errorf("got %v, want %v", got, publishTime)
	}
}

func TestClient_FallbackChain_AllFail(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer first.Close()

	t.Setenv("GOPROXY", first.URL+",direct")
	client := proxy.NewClient()
	_, err := client.GetVersionTime(context.Background(), "github.com/nonexistent/mod", "v1.0.0")
	if err == nil {
		t.Fatal("expected error when all proxies fail")
	}
}

func TestResolveBaseURL(t *testing.T) {
	tests := []struct {
		name     string
		goproxy  string
		wantBase string
	}{
		{"empty uses default", "", "https://proxy.golang.org"},
		{"custom proxy", "https://myproxy.example.com", "https://myproxy.example.com"},
		{"comma-separated takes first", "https://first.example.com,https://second.example.com", "https://first.example.com"},
		{"skips direct", "direct,https://fallback.example.com", "https://fallback.example.com"},
		{"skips off", "off", "https://proxy.golang.org"},
		{"pipe-separated", "https://first.example.com|direct", "https://first.example.com"},
		{"trailing slash stripped", "https://myproxy.example.com/", "https://myproxy.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GOPROXY", tt.goproxy)
			got := proxy.ResolveBaseURL()
			if got != tt.wantBase {
				t.Errorf("ResolveBaseURL() = %q, want %q", got, tt.wantBase)
			}
		})
	}
}
