package tui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type LogScreenModel struct {
	table table.Model
}

func newLogScreen() LogScreenModel {
	columns := []table.Column{
		{Title: "Session", Width: 20},
		{Title: "Branch", Width: 25},
		{Title: "Started", Width: 20},
		{Title: "Commits", Width: 10},
	}

	t := table.New(table.WithColumns(columns))
	t.SetStyles(table.Styles{
		Header: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99")),
		Cell:   lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
	})

	return LogScreenModel{table: t}
}

func (m LogScreenModel) Update(msg tea.Msg) (LogScreenModel, tea.Cmd) {
	return m, nil
}

func (m LogScreenModel) View() string {
	return styleBorder.Render(
		styleTitle.Render("Audit Log") + "\n\n" +
			m.table.View())
}

func (m LogScreenModel) addRow(sessionID, branch, started string, commits int) LogScreenModel {
	rows := m.table.Rows()
	rows = append(rows, []string{
		sessionID,
		branch,
		started,
		fmt.Sprintf("%d", commits),
	})
	m.table.SetRows(rows)
	return m
}
