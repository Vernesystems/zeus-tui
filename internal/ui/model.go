package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vernesystems/zeus-tui/internal/client"
)

type Tab int

const (
	TabDownloads Tab = iota
	TabUploads
	TabFiles
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Model is the main Bubble Tea model for zeus-tui.
type Model struct {
	Version       string
	client        *client.Client
	currentTab    Tab
	width         int
	height        int
	status        *client.DaemonStatus
	downloads     []client.DownloadJob
	uploads       []client.UploadPlan
	files         []client.FileItem
	pendingAction *client.AgentAction

	selectedDown    int
	selectedUp      int
	selectedFile    int
	agentActive     bool
	agentPrompt     string
	searchQuery     string
	refreshing      bool
	actionBusy      bool
	connectionError string
	statusMessage   string
	statusMsgTimer  int
}

// NewModel instantiates the TUI model.
func NewModel(c *client.Client) Model {
	return Model{
		client:      c,
		Version:     "0.1.0-alpha.2",
		currentTab:  TabDownloads,
		width:       100,
		height:      30,
		agentActive: false,
		refreshing:  true,
	}
}

// Init sets up initial commands (refresh & tick).
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.refreshDataCmd(),
		tick(),
	)
}

func (m Model) refreshDataCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		status, err := m.client.GetStatus(ctx)
		var downloads []client.DownloadJob
		var uploads []client.UploadPlan
		var files []client.FileItem
		problem := ""
		if err != nil {
			problem = err.Error()
		} else {
			downloads, err = m.client.ListDownloads(ctx)
			if err != nil {
				problem = err.Error()
			}
			uploads, err = m.client.ListUploadPlans(ctx)
			if err != nil {
				problem = err.Error()
			}
			files, err = m.client.ListFiles(ctx)
			if err != nil {
				problem = err.Error()
			}
			if status != nil {
				status.TotalSpeedBps = 0
				for _, job := range downloads {
					status.TotalSpeedBps += job.SpeedBps
				}
			}
		}
		pending := m.client.GetPendingAction()

		return dataRefreshMsg{
			status:    status,
			downloads: downloads,
			uploads:   uploads,
			files:     files,
			pending:   pending,
			problem:   problem,
		}
	}
}

type dataRefreshMsg struct {
	status    *client.DaemonStatus
	downloads []client.DownloadJob
	uploads   []client.UploadPlan
	files     []client.FileItem
	pending   *client.AgentAction
	problem   string
}

type operationMsg struct {
	err     error
	message string
}

// Update handles incoming messages and keypresses.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if m.statusMsgTimer > 0 {
			m.statusMsgTimer--
			if m.statusMsgTimer == 0 {
				m.statusMessage = ""
			}
		}
		if m.refreshing {
			return m, tick()
		}
		m.refreshing = true
		return m, tea.Batch(m.refreshDataCmd(), tick())

	case operationMsg:
		m.actionBusy = false
		if msg.err != nil {
			m.statusMessage = msg.err.Error()
		} else {
			m.statusMessage = msg.message
		}
		m.statusMsgTimer = 6
		m.pendingAction = m.client.GetPendingAction()
		if m.refreshing {
			return m, nil
		}
		m.refreshing = true
		return m, m.refreshDataCmd()
	case dataRefreshMsg:
		m.refreshing = false
		m.connectionError = msg.problem
		m.status = msg.status
		m.downloads = msg.downloads
		m.uploads = msg.uploads
		m.files = msg.files
		m.selectedDown = min(m.selectedDown, max(0, len(m.downloads)-1))
		m.selectedUp = min(m.selectedUp, max(0, len(m.uploads)-1))
		m.selectedFile = min(m.selectedFile, max(0, len(m.files)-1))
		m.pendingAction = msg.pending
		return m, nil

	case tea.KeyMsg:
		// If Agent input prompt is focused
		if m.agentActive {
			switch msg.Type {
			case tea.KeyCtrlC:
				return m, tea.Quit
			case tea.KeyEsc:
				m.agentActive = false
				m.agentPrompt = ""
				return m, nil
			case tea.KeyEnter:
				if strings.TrimSpace(m.agentPrompt) != "" {
					act, err := m.client.SubmitAgentPrompt(context.Background(), m.agentPrompt)
					if err == nil {
						m.pendingAction = act
						m.statusMessage = "Download prepared. Review the URL below."
					} else {
						m.statusMessage = err.Error()
					}
					m.agentActive = false
					m.agentPrompt = ""
					m.statusMsgTimer = 6
				}
				return m, nil
			case tea.KeyBackspace:
				if len(m.agentPrompt) > 0 {
					m.agentPrompt = m.agentPrompt[:len(m.agentPrompt)-1]
				}
				return m, nil
			case tea.KeyRunes, tea.KeySpace:
				m.agentPrompt += msg.String()
				return m, nil
			default:
				return m, nil
			}
		}

		// Standard Navigation Mode
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab":
			m.currentTab = (m.currentTab + 1) % 3
			return m, nil

		case "shift+tab":
			m.currentTab = (m.currentTab + 2) % 3
			return m, nil

		case "1":
			m.currentTab = TabDownloads
			return m, nil
		case "2":
			m.currentTab = TabUploads
			return m, nil
		case "3":
			m.currentTab = TabFiles
			return m, nil

		case "ctrl+k", "/":
			if m.actionBusy {
				return m, nil
			}
			m.agentActive = true
			return m, nil

		case "esc":
			if m.pendingAction != nil {
				m.client.ClearPendingAction()
				m.pendingAction = nil
				m.statusMessage = "Action proposal cleared."
				m.statusMsgTimer = 4
			}
			return m, nil

		case "up", "k":
			switch m.currentTab {
			case TabDownloads:
				if m.selectedDown > 0 {
					m.selectedDown--
				}
			case TabUploads:
				if m.selectedUp > 0 {
					m.selectedUp--
				}
			case TabFiles:
				if m.selectedFile > 0 {
					m.selectedFile--
				}
			}
			return m, nil

		case "down", "j":
			switch m.currentTab {
			case TabDownloads:
				if m.selectedDown < len(m.downloads)-1 {
					m.selectedDown++
				}
			case TabUploads:
				if m.selectedUp < len(m.uploads)-1 {
					m.selectedUp++
				}
			case TabFiles:
				if m.selectedFile < len(m.files)-1 {
					m.selectedFile++
				}
			}
			return m, nil

		case "enter":
			if m.pendingAction != nil && !m.actionBusy {
				id := m.pendingAction.ID
				m.actionBusy = true
				m.statusMessage = "Submitting reviewed download…"
				return m, func() tea.Msg {
					return operationMsg{err: m.client.ApproveAgentAction(id), message: "Download accepted by Zeus."}
				}
			}
			return m, nil

		case " ":
			switch m.currentTab {
			case TabDownloads:
				if len(m.downloads) > 0 && m.selectedDown < len(m.downloads) {
					job := m.downloads[m.selectedDown]
					if m.actionBusy {
						return m, nil
					}
					m.actionBusy = true
					return m, func() tea.Msg {
						return operationMsg{err: m.client.TogglePauseDownload(job.ID), message: "Download control accepted."}
					}
				}
			case TabUploads:
				if len(m.uploads) > 0 && m.selectedUp < len(m.uploads) {
					m.statusMessage = "Review upload approvals in the desktop or the physical Zeus CLI terminal."
					m.statusMsgTimer = 5
				}
			}
			return m, nil
		}
	}

	return m, nil
}

// View renders the terminal screen.
func (m Model) View() string {
	var sb strings.Builder

	// Header banner
	title := TitleStyle.Render(" ZEUS ")
	subTitle := lipgloss.NewStyle().Foreground(ColorMuted).Render(" Desktop companion  •  v" + client.DisplayText(m.Version))

	// Connection status indicator
	connBadge := BadgeWarning.Render("○ DISCONNECTED")
	speedSummary := ""
	if m.client.IsDemo() {
		connBadge = BadgeWarning.Render("DEMO · SIMULATED")
	} else if m.status != nil && m.status.Connected {
		connBadge = BadgeSuccess.Render("● LOCAL ENGINE CONNECTED")
	}
	if m.status != nil && (m.status.Connected || m.client.IsDemo()) {
		speedSummary = fmt.Sprintf("  •  Visible jobs: %s", FormatSpeed(m.status.TotalSpeedBps))
	}

	header := fmt.Sprintf("%s%s  [%s%s]\n", title, subTitle, connBadge, speedSummary)
	sb.WriteString(header + "\n")
	if m.connectionError != "" {
		sb.WriteString(BadgeWarning.Render(client.DisplayText(m.connectionError)) + "\n\n")
	}

	// Navigation Tabs
	var tabs []string
	labels := []string{"1. Downloads", "2. Cloud deliveries", "3. Managed files"}
	for i, label := range labels {
		if Tab(i) == m.currentTab {
			tabs = append(tabs, TabActiveStyle.Render(label))
		} else {
			tabs = append(tabs, TabInactiveStyle.Render(label))
		}
	}
	sb.WriteString(strings.Join(tabs, " ") + "\n\n")

	// Main Tab Content
	switch m.currentTab {
	case TabDownloads:
		start, end := pageBounds(m.selectedDown, len(m.downloads), max(1, (m.height-16)/8))
		sb.WriteString(RenderDownloads(m.downloads[start:end], m.selectedDown-start, m.width))
	case TabUploads:
		start, end := pageBounds(m.selectedUp, len(m.uploads), max(1, (m.height-16)/8))
		sb.WriteString(RenderUploads(m.uploads[start:end], m.selectedUp-start, m.width))
	case TabFiles:
		start, end := pageBounds(m.selectedFile, len(m.files), max(1, m.height-22))
		sb.WriteString(RenderFiles(m.files[start:end], m.selectedFile-start, m.searchQuery, m.width))
	}

	// Pending action box (if awaiting human approval)
	if m.pendingAction != nil {
		sb.WriteString("\n" + RenderPendingAction(m.pendingAction, m.width) + "\n")
	}

	// Status toast message
	if m.statusMessage != "" {
		sb.WriteString("\n" + lipgloss.NewStyle().Foreground(ColorSuccess).Bold(true).Render("▶ "+m.statusMessage) + "\n")
	}

	// Bottom Agent Bar
	sb.WriteString("\n" + RenderAgentBar(m.agentActive, m.agentPrompt, m.width) + "\n")

	// Bottom Keybindings Help Bar
	help := lipgloss.NewStyle().Foreground(ColorDim).Render(
		"[Tab/1-3] Switch View  •  [j/k] Navigate  •  [Space] Pause/Resume/Retry  •  [Ctrl+K] Add URL  •  [q] Quit",
	)
	sb.WriteString(help + "\nUp to 100 records per view. Use the desktop for full indexed search and agent tasks.")

	return sb.String()
}

func pageBounds(selected, count, size int) (int, int) {
	start := max(0, min(selected-size/2, count-size))
	return start, min(count, start+size)
}
