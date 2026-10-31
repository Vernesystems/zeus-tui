package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vernesystems/zeus-tui/internal/client"
	"strings"
	"testing"
)

func TestDisconnectedAndDemoAreExplicit(t *testing.T) {
	live := NewModel(client.New("", false))
	if strings.Contains(live.View(), "LOCAL ENGINE CONNECTED") || !strings.Contains(live.View(), "DISCONNECTED") {
		t.Fatal("initial state claims a connection")
	}
	model, _ := live.Update(live.refreshDataCmd()())
	if model.(Model).connectionError == "" {
		t.Fatal("connection error disappeared")
	}
	demo := NewModel(client.New("", true))
	if !strings.Contains(demo.View(), "SIMULATED") {
		t.Fatal("demo is not labeled")
	}
}
func TestFailedReviewDoesNotClaimSuccess(t *testing.T) {
	m := NewModel(client.New("", false))
	m.pendingAction = &client.AgentAction{ID: "stale"}
	model, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("no submission command")
	}
	model, _ = model.Update(cmd())
	result := model.(Model)
	if result.actionBusy || strings.Contains(result.statusMessage, "accepted") || result.statusMessage == "" {
		t.Fatal("failed submission claimed success")
	}
}
func TestPageBoundsStayValidForEmptyAndShortenedLists(t *testing.T) {
	for _, count := range []int{0, 1, 10, 100} {
		for _, selected := range []int{0, 5, 100} {
			start, end := pageBounds(selected, count, 3)
			if start < 0 || start > end || end > count || end-start > 3 {
				t.Fatalf("invalid page %d:%d of %d", start, end, count)
			}
		}
	}
}

func TestDownloadCardShowsTheRecordedDigest(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	job := client.DownloadJob{Filename: "report.pdf", Destination: "D:/fixture/report.pdf", HashAlgorithm: "SHA-256", HashDigest: digest, Status: client.StatusCompleted}
	view := RenderDownloads([]client.DownloadJob{job}, 0, 240)
	if !strings.Contains(view, digest) {
		t.Fatal("download card omits the recorded digest")
	}
	job.HashDigest = ""
	if !strings.Contains(RenderDownloads([]client.DownloadJob{job}, 0, 240), "Hash: not recorded") {
		t.Fatal("missing digest is not explained")
	}
}
