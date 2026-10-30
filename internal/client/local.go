package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
)

type LocalOptions struct {
	CLI, DesktopHome string
	Standalone       bool
}

// NewLocal uses the shipped CLI's authenticated IPC, never an unauthenticated HTTP port.
// The desktop profile is selected by default; explicit standalone mode honors normal CLI discovery.
func NewLocal(opts LocalOptions) (*Client, error) {
	exe, err := findCLI(opts.CLI)
	if err != nil {
		return nil, err
	}
	env := childEnv(os.Environ())
	if !opts.Standalone {
		home, contained, err := desktopHome(opts.DesktopHome)
		if err != nil {
			return nil, err
		}
		profile := "zeus-app"
		if contained {
			sum := sha256.Sum256([]byte(strings.ToLower(home)))
			profile += "-" + hex.EncodeToString(sum[:4])
		}
		env = overrideEnv(env, map[string]string{
			"ZEUS_CONFIG_DIR":  filepath.Join(home, "zeus", "config"),
			"ZEUS_STATE_DIR":   filepath.Join(home, "zeus", "state"),
			"ZEUS_RUNTIME_DIR": filepath.Join(home, "zeus", "run"),
			"ZEUS_PROFILE":     profile,
		})
	}
	c := &Client{baseURL: "local authenticated IPC"}
	c.runCLI = func(ctx context.Context, args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, append([]string{"--json", "--no-color"}, args...)...)
		cmd.Env = env
		cmd.Dir = filepath.Dir(exe)
		hideWindow(cmd)
		var out boundedOutput
		cmd.Stdout = &out
		cmd.Stderr = io.Discard // Do not echo private URLs or provider diagnostics into the TUI.
		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				return nil, errors.New("Zeus did not respond in time; check that the desktop engine is running")
			}
			return nil, errors.New("Zeus command failed; open the desktop to check the engine, profile and requested operation")
		}
		return out.Bytes(), nil
	}
	return c, nil
}

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 4*1024*1024 {
		return 0, errors.New("Zeus response exceeds 4 MiB")
	}
	return b.Buffer.Write(p)
}

func findCLI(explicit string) (string, error) {
	if explicit == "" {
		explicit = os.Getenv("ZEUS_CLI")
	}
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", errors.New("--cli must be an absolute executable path")
		}
		if st, err := os.Stat(explicit); err == nil && st.Mode().IsRegular() {
			return explicit, nil
		}
		return "", errors.New("the selected Zeus CLI does not exist")
	}
	name := "zeus"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), name))
	}
	if dir := os.Getenv("ZEUS_BIN_DIR"); filepath.IsAbs(dir) {
		candidates = append(candidates, filepath.Join(dir, name))
	}
	if runtime.GOOS == "windows" {
		for _, root := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles")} {
			if filepath.IsAbs(root) {
				candidates = append(candidates, filepath.Join(root, "Zeus", name))
			}
		}
	}
	for _, path := range candidates {
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			return path, nil
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return filepath.Abs(path)
	}
	return "", errors.New("Zeus CLI not found; install the desktop or pass --cli with its executable path")
}

func desktopHome(explicit string) (string, bool, error) {
	if explicit == "" {
		explicit = os.Getenv("ZEUS_APP_HOME")
	}
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", false, errors.New("--desktop-home must be absolute")
		}
		return filepath.Clean(explicit), true, nil
	}
	if exe, err := os.Executable(); err == nil {
		portable := filepath.Join(filepath.Dir(exe), "ZeusData")
		if st, err := os.Stat(portable); err == nil && st.IsDir() {
			return portable, true, nil
		}
	}
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("LOCALAPPDATA")
	case "darwin":
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "Library", "Application Support")
	default:
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".local", "share")
		}
	}
	if !filepath.IsAbs(base) {
		return "", false, errors.New("cannot locate the desktop data folder; pass --desktop-home")
	}
	return filepath.Join(base, "dev.verne.zeus.client"), false, nil
}

// Pass operating-system paths and Zeus profile locations, never subscription-agent/API credentials.
func childEnv(env []string) []string {
	allowed := map[string]bool{}
	for _, key := range strings.Fields("SYSTEMROOT WINDIR COMSPEC PATH PATHEXT USERPROFILE HOME HOMEDRIVE HOMEPATH LOCALAPPDATA APPDATA TEMP TMP TMPDIR LANG LC_ALL NO_COLOR XDG_DATA_HOME XDG_CONFIG_HOME XDG_RUNTIME_DIR SSL_CERT_FILE SSL_CERT_DIR ZEUS_PROFILE ZEUS_CONFIG_DIR ZEUS_STATE_DIR ZEUS_RUNTIME_DIR") {
		allowed[key] = true
	}
	var out []string
	for _, item := range env {
		key, _, ok := strings.Cut(item, "=")
		if ok && allowed[strings.ToUpper(key)] {
			out = append(out, item)
		}
	}
	return out
}

func overrideEnv(env []string, values map[string]string) []string {
	out := make([]string, 0, len(env)+len(values))
	for _, item := range env {
		k, _, _ := strings.Cut(item, "=")
		if _, ok := values[strings.ToUpper(k)]; !ok {
			out = append(out, item)
		}
	}
	for k, v := range values {
		out = append(out, k+"="+v)
	}
	return out
}

func (c *Client) call(ctx context.Context, out any, args ...string) error {
	if c.runCLI == nil {
		return errors.New("no local Zeus connection is configured")
	}
	data, err := c.runCLI(ctx, args...)
	if err != nil {
		return err
	}
	if len(data) > 4*1024*1024 {
		return errors.New("Zeus response exceeds 4 MiB")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("Zeus returned an incompatible response; use matching CLI and desktop versions")
	}
	return nil
}

// DisplayText prevents filenames, server metadata or URLs from issuing terminal controls.
func DisplayText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, s)
}
func state(s string) Status {
	switch s {
	case "downloading", "running":
		return StatusRunning
	case "paused":
		return StatusPaused
	case "completed":
		return StatusCompleted
	case "failed":
		return StatusFailed
	case "queued":
		return StatusQueued
	}
	return Status(DisplayText(strings.ToUpper(s)))
}
func (c *Client) localStatus(ctx context.Context) (*DaemonStatus, error) {
	var wire struct {
		Daemon struct {
			Version string `json:"version"`
		} `json:"daemon"`
		Uptime int64          `json:"uptime_ms"`
		Jobs   map[string]int `json:"jobs"`
	}
	if err := c.call(ctx, &wire, "status"); err != nil {
		return &DaemonStatus{DaemonURL: c.baseURL}, err
	}
	if wire.Daemon.Version == "" {
		return &DaemonStatus{DaemonURL: c.baseURL}, errors.New("Zeus status has no daemon identity")
	}
	return &DaemonStatus{Connected: true, Version: DisplayText(wire.Daemon.Version), DaemonURL: c.baseURL, UptimeSeconds: wire.Uptime / 1000, ActiveDown: wire.Jobs["downloading"]}, nil
}
func (c *Client) localDownloads(ctx context.Context) ([]DownloadJob, error) {
	var wire struct {
		Items []struct {
			ID       string    `json:"id"`
			State    string    `json:"state"`
			Filename string    `json:"filename"`
			URL      string    `json:"url_redacted"`
			Path     string    `json:"path"`
			Done     int64     `json:"bytes_done"`
			Total    int64     `json:"bytes_total"`
			Speed    int64     `json:"rate_ewma"`
			ETA      int       `json:"eta_s"`
			SHA      string    `json:"sha256"`
			Created  time.Time `json:"created_at"`
		} `json:"items"`
	}
	if err := c.call(ctx, &wire, "ls", "--limit", "100"); err != nil {
		return nil, err
	}
	if wire.Items == nil {
		return nil, errors.New("Zeus job response has no items")
	}
	jobs := make([]DownloadJob, 0, len(wire.Items))
	for _, j := range wire.Items {
		name := j.Filename
		if name == "" {
			name = "Resolving filename…"
		}
		total := j.Total
		if total == 0 && j.State == "completed" {
			total = j.Done
		}
		jobs = append(jobs, DownloadJob{ID: j.ID, URL: DisplayText(j.URL), Filename: DisplayText(name), Destination: DisplayText(j.Path), TotalBytes: total, CompletedBytes: j.Done, SpeedBps: j.Speed, ETASeconds: j.ETA, Status: state(j.State), HashAlgorithm: "SHA-256", HashDigest: DisplayText(j.SHA), CreatedAt: j.Created})
	}
	return jobs, nil
}
func (c *Client) localToggle(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jobs, err := c.localDownloads(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.ID == id {
			action := ""
			switch job.Status {
			case StatusRunning, StatusQueued:
				action = "pause"
			case StatusPaused:
				action = "resume"
			case StatusFailed:
				action = "retry"
			default:
				return errors.New("this job cannot be paused, resumed or retried in its current state")
			}
			var result json.RawMessage
			return c.call(ctx, &result, action, id)
		}
	}
	return errors.New("the selected job is no longer in this page; refresh and select it again")
}
func (c *Client) localFiles(ctx context.Context) ([]FileItem, error) {
	var wire struct {
		Items []struct {
			Root     string    `json:"root"`
			Path     string    `json:"path"`
			Size     int64     `json:"size_bytes"`
			Modified time.Time `json:"modified_at"`
			SHA      string    `json:"sha256"`
		} `json:"items"`
	}
	if err := c.call(ctx, &wire, "files", "list", "--recursive", "--limit", "100"); err != nil {
		return nil, err
	}
	if wire.Items == nil {
		return nil, errors.New("Zeus file response has no items")
	}
	items := make([]FileItem, 0, len(wire.Items))
	for _, f := range wire.Items {
		path := filepath.Join(f.Root, f.Path)
		items = append(items, FileItem{Name: DisplayText(filepath.Base(path)), Path: DisplayText(path), SizeBytes: f.Size, ModTime: f.Modified, Hash: DisplayText(f.SHA)})
	}
	return items, nil
}
func (c *Client) localUploads(ctx context.Context) ([]UploadPlan, error) {
	var wire struct {
		Deliveries []struct {
			ID        string    `json:"delivery_id"`
			State     string    `json:"state"`
			Committed int64     `json:"committed_bytes"`
			Created   time.Time `json:"created_at"`
			Plan      struct {
				Source      string `json:"source_redacted"`
				Destination string `json:"destination"`
				Name        string `json:"remote_name"`
				Size        int64  `json:"size_bytes"`
				Hash        string `json:"expected_sha256"`
			} `json:"plan"`
		} `json:"deliveries"`
	}
	if err := c.call(ctx, &wire, "cloud", "list", "--limit", "100"); err != nil {
		return nil, err
	}
	if wire.Deliveries == nil {
		return nil, errors.New("Zeus delivery response has no deliveries")
	}
	items := make([]UploadPlan, 0, len(wire.Deliveries))
	for _, d := range wire.Deliveries {
		items = append(items, UploadPlan{ID: d.ID, SourcePath: DisplayText(d.Plan.Source), Destination: DisplayText(d.Plan.Destination + "/" + d.Plan.Name), TotalBytes: d.Plan.Size, SentBytes: d.Committed, SourceHash: DisplayText(d.Plan.Hash), Status: state(d.State), Reviewed: d.State != "awaiting_approval", CreatedAt: d.Created})
	}
	return items, nil
}

func (c *Client) stageDownload(text string) (*AgentAction, error) {
	raw := strings.TrimSpace(text)
	if len(raw) > 8192 || strings.ContainsAny(raw, "\r\n\t ") {
		return nil, errors.New("paste one HTTP(S) URL; use the desktop Agent panel for natural-language tasks")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("enter an HTTP(S) URL without embedded credentials")
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, errors.New("could not prepare a review")
	}
	shown := *u
	shown.RawQuery = ""
	shown.Fragment = ""
	shown.ForceQuery = false
	suffix := ""
	if u.RawQuery != "" {
		suffix = "?…"
	}
	a := &AgentAction{ID: hex.EncodeToString(token[:]), ActionType: "download", Summary: "Add this URL to your local Zeus engine", Source: DisplayText(shown.String() + suffix), Destination: "Configured desktop download folder", RequiresApproval: true}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dispatching {
		return nil, errors.New("a reviewed download is still being submitted")
	}
	c.mockAction = a
	c.pendingURL = raw
	return cloneAction(a), nil
}
func (c *Client) dispatchDownload(id string) error {
	c.mu.Lock()
	if c.mockAction == nil || c.mockAction.ID != id || c.pendingURL == "" || c.dispatching {
		c.mu.Unlock()
		return errors.New("the download review is missing, stale or already being submitted")
	}
	raw := c.pendingURL
	c.dispatching = true
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var result struct {
		Jobs []struct {
			ID string `json:"job_id"`
		} `json:"jobs"`
	}
	err := c.call(ctx, &result, "get", "--idempotency-key", "tui-"+id, "--", raw)
	if err == nil && (len(result.Jobs) != 1 || !strings.HasPrefix(result.Jobs[0].ID, "job_")) {
		err = errors.New("Zeus did not accept the download; check the desktop review")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dispatching = false
	if err == nil && c.mockAction != nil && c.mockAction.ID == id {
		c.mockAction = nil
		c.pendingURL = ""
	}
	return err
}
