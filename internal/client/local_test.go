package client

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLiveFailureNeverReturnsDemoData(t *testing.T) {
	c := New("http://127.0.0.1:1", false)
	st, err := c.GetStatus(context.Background())
	if err == nil || st.Connected || st.ActiveDown != 0 {
		t.Fatal("missing local configuration was disguised as live status")
	}
	jobs, err := c.ListDownloads(context.Background())
	if err == nil || len(jobs) != 0 {
		t.Fatal("missing local configuration returned simulated downloads")
	}
	files, err := c.ListFiles(context.Background())
	if err == nil || len(files) != 0 {
		t.Fatal("missing local configuration returned simulated files")
	}
}
func TestDesktopJobWireFormatAndRealControl(t *testing.T) {
	var calls [][]string
	c := &Client{runCLI: func(ctx context.Context, args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		if args[0] == "pause" {
			return []byte(`{"ok":true}`), nil
		}
		return []byte(`{"items":[{"id":"job_example","state":"downloading","filename":"report.pdf","url_redacted":"https://example.org/report?…","bytes_done":4096,"bytes_total":8192,"rate_ewma":1024,"eta_s":4,"created_at":"2026-10-31T00:00:00.000Z"}]}`), nil
	}}
	jobs, err := c.ListDownloads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Filename != "report.pdf" || jobs[0].SpeedBps != 1024 || jobs[0].CreatedAt.Year() != 2026 || len(jobs[0].Segments) != 0 {
		t.Fatalf("bad job decoding: %+v", jobs)
	}
	if err := c.TogglePauseDownload("job_example"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls[len(calls)-1], []string{"pause", "job_example"}) {
		t.Fatal(calls)
	}
}
func TestURLReviewIsBoundedPrivateAndRequired(t *testing.T) {
	var calls [][]string
	fail := true
	c := &Client{runCLI: func(ctx context.Context, args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		if fail {
			return nil, errors.New("fixture unavailable")
		}
		return []byte(`{"jobs":[{"job_id":"job_fixture"}]}`), nil
	}}
	raw := "https://example.invalid/report?token=fixture-secret&literal=$(whoami)"
	action, err := c.SubmitAgentPrompt(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 || strings.Contains(action.Source, "fixture-secret") {
		t.Fatal("proposal performed an effect or exposed a URL query")
	}
	if c.ApproveAgentAction("stale-review") == nil || len(calls) != 0 {
		t.Fatal("stale review dispatched")
	}
	if c.ApproveAgentAction(action.ID) == nil || c.GetPendingAction() == nil {
		t.Fatal("failed submission was reported as successful")
	}
	fail = false
	if err := c.ApproveAgentAction(action.ID); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls[0], calls[1]) || calls[1][len(calls[1])-1] != raw || calls[1][len(calls[1])-2] != "--" {
		t.Fatal("retry changed its intent or shell-separated URL arguments")
	}
	if c.GetPendingAction() != nil || c.ApproveAgentAction(action.ID) == nil {
		t.Fatal("completed review remained replayable")
	}
	for _, bad := range []string{"ftp://example.org/a", "https://user:pass@example.org/a", "rename all files", "https://example.org/a\n--output C:/", "javascript:alert(1)"} {
		if _, err := c.SubmitAgentPrompt(context.Background(), bad); err == nil {
			t.Fatalf("accepted unsupported input %q", bad)
		}
	}
}
func TestChildEnvironmentAndTerminalText(t *testing.T) {
	env := childEnv([]string{"PATH=tools", "SystemRoot=C:\\Windows", "OPENAI_API_KEY=secret", "ANTHROPIC_API_KEY=secret", "claudecode=1", "CLAUDE_CODE_OAUTH_TOKEN=secret", "ZEUS_STATE_DIR=state"})
	for _, item := range env {
		if strings.Contains(item, "secret") || strings.HasPrefix(strings.ToLower(item), "claude") {
			t.Fatal("credential inheritance")
		}
	}
	if len(env) != 3 {
		t.Fatal("lost necessary OS/profile paths")
	}
	if got := DisplayText("report\x1b[2J\u202e.pdf\n"); strings.ContainsAny(got, "\x1b\u202e\n") {
		t.Fatal("terminal controls retained")
	}
}
func TestMalformedAndOversizedResponsesFailClosed(t *testing.T) {
	for _, data := range []string{"{}", "not-json", strings.Repeat("x", 4*1024*1024+1)} {
		c := &Client{runCLI: func(context.Context, ...string) ([]byte, error) { return []byte(data), nil }}
		if jobs, err := c.ListDownloads(context.Background()); err == nil || len(jobs) != 0 {
			t.Fatal("bad response accepted")
		}
	}
}
