package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type commitRow struct {
	sha   string
	time  string
	ins   int
	del   int
	files int
}

type DashboardModel struct {
	branch   string
	started  string
	commits  []commitRow
	totalIns int
	totalDel int
}

func newDashboard() DashboardModel {
	return DashboardModel{
		branch:  "no active session",
		started: "—",
	}
}

func (d DashboardModel) Update(msg tea.Msg) (DashboardModel, tea.Cmd) {
	return d, nil
}

func (d DashboardModel) addCommit(msg CommitMadeMsg) DashboardModel {
	d.commits = append([]commitRow{{
		sha:   msg.SHA,
		time:  msg.Timestamp,
		ins:   msg.Ins,
		del:   msg.Del,
		files: msg.Files,
	}}, d.commits...)

	d.totalIns += msg.Ins
	d.totalDel += msg.Del
	return d
}

func (d DashboardModel) View() string {
	info := styleBorder.Render(strings.Join([]string{
		styleTitle.Render("Session"),
		"",
		fmt.Sprintf("%-10s %s", "Branch:", styleMuted.Render(d.branch)),
		fmt.Sprintf("%-10s %s", "Started:", styleMuted.Render(d.started)),
		fmt.Sprintf("%-10s %s", "Commits:", fmt.Sprintf("%d", len(d.commits))),
		fmt.Sprintf("%-10s %s",
			"Changes:",
			styleSuccess.Render(fmt.Sprintf("+%d", d.totalIns))+
				styleMuted.Render(fmt.Sprintf(" -%d", d.totalDel))),
	}, "\n"))

	var rows []string
	rows = append(rows, styleMuted.Render(
		fmt.Sprintf("  %-8s %-10s %-6s %-6s %s",
			"SHA", "TIME", "+INS", "-DEL", "FILES")))

	for i, c := range d.commits {
		if i >= 8 {
			break
		}
		rows = append(rows, fmt.Sprintf("  %-8s %-10s %s %s %d file(s)",
			c.sha,
			c.time,
			styleSuccess.Render(fmt.Sprintf("+%-4d", c.ins)),
			lipgloss.NewStyle().Foreground(lipgloss.Color("196")).
				Render(fmt.Sprintf("-%-4d", c.del)),
			c.files,
		))
	}

	if len(d.commits) == 0 {
		rows = append(rows, styleMuted.Render("  no commits yet — save a file to trigger one"))
	}

	feed := styleBorder.Render(
		styleTitle.Render("Recent commits") + "\n\n" +
			strings.Join(rows, "\n"))

	return lipgloss.JoinHorizontal(lipgloss.Top, info, "  ", feed)
}
