package update

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const wantLshManualHint = "git pull && go build -o lsh ./cmd/lsh"

type recordingTransport struct {
	mu   sync.Mutex
	urls []string
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	rt.urls = append(rt.urls, req.URL.String())
	rt.mu.Unlock()
	return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Header: http.Header{}, Request: req}, nil
}

// lsh is a fork build updated by hand: the check must not query anything for it.
func TestCheckAllNeverQueriesLsh(t *testing.T) {
	orig := httpClient
	rt := &recordingTransport{}
	httpClient = &http.Client{Transport: rt}
	t.Cleanup(func() { httpClient = orig })

	results := CheckAll(context.Background(), "1.0.0", system.PlatformProfile{OS: "darwin"})

	for _, r := range results {
		if r.Tool.Name == "lsh" {
			t.Fatalf("CheckAll returned a lsh result: %+v", r)
		}
	}
	for _, u := range rt.urls {
		if strings.Contains(u, "/lsh/") || strings.Contains(u, "/lsh@") {
			t.Fatalf("CheckAll queried lsh: %s", u)
		}
	}
	if got := len(CheckFiltered(context.Background(), "1.0.0", system.PlatformProfile{OS: "darwin"}, []string{"lsh"})); got != 0 {
		t.Fatalf("CheckFiltered(lsh) = %d results, want 0", got)
	}
}

func TestRenderCLIShowsLshManualHint(t *testing.T) {
	out := RenderCLI([]UpdateResult{{Tool: ToolInfo{Name: "engram"}, InstalledVersion: "1.0.0", LatestVersion: "1.0.0", Status: UpToDate}})
	if !strings.Contains(out, wantLshManualHint) {
		t.Fatalf("RenderCLI missing %q:\n%s", wantLshManualHint, out)
	}
}
