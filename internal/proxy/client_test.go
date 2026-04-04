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
		resp := struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{
			Version: "v1.2.3",
			Time:    publishTime,
		}
		json.NewEncoder(w).Encode(resp)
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
	// Go proxy protocol requires uppercase letters to be escaped as !lowercase
	publishTime := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// "GitHub" -> "!git!hub" in module path encoding
		expected := "/github.com/!my!org/mod/@v/v1.0.0.info"
		if r.URL.Path != expected {
			t.Errorf("got path %q, want %q", r.URL.Path, expected)
			http.NotFound(w, r)
			return
		}
		resp := struct {
			Version string    `json:"Version"`
			Time    time.Time `json:"Time"`
		}{
			Version: "v1.0.0",
			Time:    publishTime,
		}
		json.NewEncoder(w).Encode(resp)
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
