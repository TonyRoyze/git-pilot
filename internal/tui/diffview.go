package tui

import (
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

type DiffViewModel struct {
	viewport viewport.Model
	sha      string
	message  string
	diff     string
}

func newDiffView() DiffViewModel {
	vp := viewport.New(80, 20)
	return DiffViewModel{viewport: vp}
}

func (m DiffViewModel) Update(msg tea.Msg) (DiffViewModel, tea.Cmd) {
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m DiffViewModel) View() string {
	return styleBorder.Render(
		styleTitle.Render("Diff: "+m.sha) + "\n\n" +
			m.viewport.View())
}

func (m DiffViewModel) setDiff(sha, message, diff string) DiffViewModel {
	m.sha = sha
	m.message = message
	m.diff = diff
	m.viewport.SetContent(diff)
	return m
}
