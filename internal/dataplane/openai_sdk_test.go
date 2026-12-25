package dataplane_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

type sdkResult struct {
	IDs      []string `json:"ids"`
	Text     string   `json:"text"`
	Finish   string   `json:"finish"`
	Total    int      `json:"total"`
	Run      string   `json:"run"`
	Error    string   `json:"error"`
	Status   int      `json:"status"`
	Code     string   `json:"code"`
	Attempts int      `json:"attempts"`
}

func (p *plane) sdk(t *testing.T, scenario string) sdkResult {
	t.Helper()
	// NOTE: a developer without node may skip; CI must not lose the test unnoticed.
	unavailable := t.Skip
	if os.Getenv("CI") != "" {
		unavailable = t.Fatal
	}
	node, err := exec.LookPath("node")
	if err != nil {
		unavailable("node is not installed")
	}
	if _, err := os.Stat("../../apps/runtime/node_modules/openai"); err != nil {
		unavailable("the OpenAI SDK is not installed; run pnpm install")
	}
	// NOTE: the requests come from another process, so this atomic is what orders the test's setup before the handler for -race.
	var set atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set.Load()
		p.srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	set.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "testdata/openai/sdk.mjs")
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "OAGENT_SCENARIO=" + scenario, "OAGENT_KEY=" + projectKey,
		"OAGENT_BASE_URL=" + srv.URL + "/api/v1/openai",
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	var out sdkResult
	require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	return out
}

func TestOpenAISDK_Works(t *testing.T) {
	p := newPlane(t, 1)
	p.replies(t, "plain_reply")
	p.replies(t, "plain_reply")

	assert.Equal(t, sdkResult{IDs: []string{"AGENTpub"}, Attempts: 1}, p.sdk(t, "models"))

	got := p.sdk(t, "create")
	assert.Equal(t, sdkResult{Text: "Hi, how can I help?", Finish: "stop", Total: 129, Run: got.Run, Attempts: 1}, got)
	assert.NotEmpty(t, got.Run)

	assert.Equal(t, sdkResult{Text: "Hi, how can I help?", Finish: "stop", Total: 129, Attempts: 1}, p.sdk(t, "stream"))
}

// SECURITY: the SDK retries 409 and 5xx on its own, which would run the agent's tools a second time.
func TestOpenAISDK_AFailedRunIsExecutedOnce(t *testing.T) {
	for _, scenario := range []string{"create", "failStream"} {
		t.Run(scenario, func(t *testing.T) {
			p := newPlane(t, 1)
			for range 3 {
				p.replies(t, "model_error")
			}

			got := p.sdk(t, scenario)

			assert.Equal(t, 500, got.Status)
			assert.Equal(t, string(apperror.CodeRunRuntimeFailed), got.Code)
			assert.Equal(t, 1, got.Attempts)
			assert.Len(t, p.store.AllRuns(), 1)
			assert.Len(t, p.rt.Requests, 1)
		})
	}
}

func TestOpenAISDK_ApprovalIs422AndAskedOnce(t *testing.T) {
	p := newPlane(t, 1)
	p.rt.Replies = []fakes.RuntimeReply{{Stream: approvalStream(t)}, {Stream: approvalStream(t)}}

	got := p.sdk(t, "create")

	assert.Equal(t, 422, got.Status)
	assert.Equal(t, 1, got.Attempts)
	assert.Len(t, p.store.AllRuns(), 1)
}

// NOTE: the control for the two above: the SDK does retry a refusal that started no run.
func TestOpenAISDK_RetriesARefusalThatStartedNoRun(t *testing.T) {
	p := newPlane(t, 1)
	p.runtimeReady = false

	got := p.sdk(t, "create")

	assert.Equal(t, 503, got.Status)
	assert.Equal(t, 3, got.Attempts)
	assert.Empty(t, p.store.AllRuns())
}

func TestOpenAISDK_AbortCancelsTheRun(t *testing.T) {
	p := newPlane(t, 1)
	p.rt.Replies = []fakes.RuntimeReply{{Stream: cut(runtimeStream(t, "plain_reply")), Block: true}}

	p.sdk(t, "abort")

	assert.Equal(t, run.StatusCancelled, p.settled(t).Status)
}
