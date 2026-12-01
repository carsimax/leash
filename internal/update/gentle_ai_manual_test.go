package update

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const wantGentleAIManualHint = "git pull && go build -o gentle-ai ./cmd/gentle-ai"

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

// gentle-ai is a fork build updated by hand: the check must not query anything for it.
func TestCheckAllNeverQueriesGentleAI(t *testing.T) {
	orig := httpClient
	rt := &recordingTransport{}
	httpClient = &http.Client{Transport: rt}
	t.Cleanup(func() { httpClient = orig })

	results := CheckAll(context.Background(), "1.0.0", system.PlatformProfile{OS: "linux", PackageManager: "apt"})

	for _, r := range results {
		if r.Tool.Name == "gentle-ai" {
			t.Fatalf("CheckAll returned a gentle-ai result: %+v", r)
		}
	}
	for _, u := range rt.urls {
		if strings.Contains(u, "/gentle-ai/") || strings.Contains(u, "/gentle-ai@") {
			t.Fatalf("CheckAll queried gentle-ai: %s", u)
		}
	}
	if got := len(CheckFiltered(context.Background(), "1.0.0", system.PlatformProfile{OS: "linux"}, []string{"gentle-ai"})); got != 0 {
		t.Fatalf("CheckFiltered(gentle-ai) = %d results, want 0", got)
	}
}

func TestRenderCLIShowsGentleAIManualHint(t *testing.T) {
	out := RenderCLI([]UpdateResult{{Tool: ToolInfo{Name: "engram"}, InstalledVersion: "1.0.0", LatestVersion: "1.0.0", Status: UpToDate}})
	if !strings.Contains(out, wantGentleAIManualHint) {
		t.Fatalf("RenderCLI missing %q:\n%s", wantGentleAIManualHint, out)
	}
}
