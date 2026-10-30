package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vernesystems/zeus-tui/internal/client"
	"github.com/vernesystems/zeus-tui/internal/ui"
)

var (
	version = "0.1.0-alpha.2"
)

func main() {
	cliPath := flag.String("cli", "", "Absolute path to the desktop zeus executable")
	desktopHome := flag.String("desktop-home", "", "Desktop data folder (portable or test installation)")
	standalone := flag.Bool("standalone", false, "Use the normal CLI profile instead of the desktop profile")
	daemonURL := flag.String("daemon-url", "", "Removed: use authenticated local IPC through --cli")
	demoMode := flag.Bool("demo", false, "Run in interactive simulation demo mode")
	showVersion := flag.Bool("version", false, "Show zeus-tui version")
	flag.Parse()

	if *showVersion {
		fmt.Printf("zeus-tui version %s\n", version)
		os.Exit(0)
	}

	if *daemonURL != "" || (*standalone && *desktopHome != "") {
		fmt.Fprintln(os.Stderr, "Use --cli and optionally --desktop-home, or --standalone. The daemon has no public HTTP endpoint.")
		os.Exit(2)
	}
	var c *client.Client
	var err error
	if *demoMode {
		c = client.New("explicit demo", true)
	} else {
		c, err = client.NewLocal(client.LocalOptions{CLI: *cliPath, DesktopHome: *desktopHome, Standalone: *standalone})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	m := ui.NewModel(c)
	m.Version = version

	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running zeus-tui: %v\n", err)
		os.Exit(1)
	}
}
