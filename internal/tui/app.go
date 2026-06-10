package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("99"))

	styleMuted = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	styleSuccess = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42"))

	styleBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("238")).
			Padding(0, 1)
)

type CommitMadeMsg struct {
	SHA       string
	Timestamp string
	Files     int
	Ins       int
	Del       int
}

type ErrMsg struct{ Err error }

type screen int

const (
	screenDashboard screen = iota
	screenLog
	screenDiff
)

type Model struct {
	screen    screen
	dashboard DashboardModel
	width     int
	height    int
}

func initialModel() Model {
	return Model{
		screen:    screenDashboard,
		dashboard: newDashboard(),
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "l":
			m.screen = screenLog
		case "d":
			m.screen = screenDashboard
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case CommitMadeMsg:
		m.dashboard = m.dashboard.addCommit(msg)
		return m, nil

	case ErrMsg:
		return m, nil
	}

	var cmd tea.Cmd
	switch m.screen {
	case screenDashboard:
		m.dashboard, cmd = m.dashboard.Update(msg)
	}
	return m, cmd
}

func (m Model) View() string {
	header := styleTitle.Render("GitPilot") +
		styleMuted.Render("  ai-aware version control")

	var body string
	switch m.screen {
	case screenDashboard:
		body = m.dashboard.View()
	case screenLog:
		body = "Audit log — press [d] to go back"
	}

	footer := styleMuted.Render("[s] start  [e] end  [l] log  [q] quit")

	return fmt.Sprintf("%s\n\n%s\n\n%s", header, body, footer)
}

func Run() error {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
