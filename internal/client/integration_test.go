package client

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Started by Zeus's s14-tui acceptance driver with a fresh desktop profile and loopback fixtures.
func TestDesktopIntegration(t *testing.T) {
	home := os.Getenv("ZEUS_TUI_INTEGRATION_HOME")
	if home == "" {
		t.Skip("requires the isolated desktop acceptance driver")
	}
	quick := os.Getenv("ZEUS_TUI_QUICK_URL")
	slow := os.Getenv("ZEUS_TUI_SLOW_URL")
	for _, raw := range []string{quick, slow} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
			t.Fatal("integration accepts only the driver's loopback HTTP fixtures")
		}
	}
	c, err := NewLocal(LocalOptions{CLI: os.Getenv("ZEUS_TUI_CLI"), DesktopHome: home})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	status, err := c.GetStatus(ctx)
	if err != nil || !status.Connected {
		t.Fatalf("desktop connection failed: %v", err)
	}
	jobs, err := c.ListDownloads(ctx)
	if err != nil || len(jobs) != 0 {
		t.Fatal("the acceptance profile must start without jobs")
	}
	enqueue := func(raw string) {
		t.Helper()
		action, err := c.SubmitAgentPrompt(ctx, raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.ApproveAgentAction(action.ID); err != nil {
			t.Fatal(err)
		}
	}
	awaitJob := func(name string, match func(DownloadJob) bool) DownloadJob {
		t.Helper()
		deadline := time.Now().Add(65 * time.Second)
		for time.Now().Before(deadline) {
			jobs, err := c.ListDownloads(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, job := range jobs {
				if job.Filename == name {
					if job.Status == StatusFailed {
						t.Fatalf("fixture job failed: %s", name)
					}
					if match(job) {
						return job
					}
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", name)
		return DownloadJob{}
	}
	enqueue(quick)
	done := awaitJob("report.pdf", func(j DownloadJob) bool { return j.Status == StatusCompleted })
	if done.HashDigest != os.Getenv("ZEUS_TUI_QUICK_SHA") || !strings.HasSuffix(done.Destination, "report.pdf") {
		t.Fatal("download result does not match fixture bytes/name")
	}
	files, err := c.ListFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range files {
		if file.Name == "report.pdf" && file.Hash == done.HashDigest {
			found = true
		}
	}
	if !found {
		t.Fatal("the desktop file is absent from the TUI's real file listing")
	}
	uploads, err := c.ListUploadPlans(ctx)
	if err != nil || len(uploads) != 0 {
		t.Fatalf("cloud status returned fake or unreadable deliveries: %v", err)
	}
	enqueue(slow)
	running := awaitJob("tui-resume.bin", func(j DownloadJob) bool { return j.Status == StatusRunning })
	if err := c.TogglePauseDownload(running.ID); err != nil {
		t.Fatal(err)
	}
	awaitJob("tui-resume.bin", func(j DownloadJob) bool { return j.Status == StatusPaused })
	if err := c.TogglePauseDownload(running.ID); err != nil {
		t.Fatal(err)
	}
	resumed := awaitJob("tui-resume.bin", func(j DownloadJob) bool { return j.Status == StatusCompleted })
	if resumed.HashDigest != os.Getenv("ZEUS_TUI_SLOW_SHA") {
		t.Fatal("paused/resumed fixture hash differs")
	}
	t.Log("Shared desktop profile, reviewed enqueue, file listing, real cloud status, pause/resume and both hashes verified")
}
