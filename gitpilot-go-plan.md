# GitPilot — Go + Bubble Tea Implementation Plan
> AI-aware git auto-branching & audit trail CLI/TUI tool

---

## Tech Stack

| Layer | Library | Version |
|---|---|---|
| Language | Go | 1.22+ |
| TUI framework | [Bubble Tea](https://github.com/charmbracelet/bubbletea) | v0.27 |
| TUI components | [Bubbles](https://github.com/charmbracelet/bubbles) | v0.18 |
| Styling | [Lip Gloss](https://github.com/charmbracelet/lipgloss) | v0.12 |
| CLI | [Cobra](https://github.com/spf13/cobra) | v1.8 |
| File watching | [fsnotify](https://github.com/fsnotify/fsnotify) | v1.7 |
| Git | [go-git](https://github.com/go-git/go-git) | v5 |
| Config | [Viper](https://github.com/spf13/viper) | v1.19 |
| SQLite | [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | latest |
| AI (Phase 3) | [ollama/ollama/api](https://github.com/ollama/ollama) | latest |

> `modernc.org/sqlite` is pure Go — no CGo, no `.so` files. The final binary is fully self-contained.

---

## Project Structure

```
gitpilot/
├── cmd/
│   └── gitpilot/
│       └── main.go            # Entry point, cobra root command
├── internal/
│   ├── session/
│   │   └── session.go         # Branch creation, marker file, lifecycle
│   ├── watcher/
│   │   └── watcher.go         # fsnotify wrapper → ChangeEvent channel
│   ├── committer/
│   │   └── committer.go       # Diff stat parser + message builder
│   ├── audit/
│   │   └── audit.go           # SQLite schema, read/write helpers
│   ├── gitpilot/
│   │   ├── summariser.go      # Summariser interface
│   │   └── gemma.go           # Gemma 4 via ollama (Phase 3)
│   └── tui/
│       ├── app.go             # Bubble Tea root model + program
│       ├── dashboard.go       # Main screen: session info + commit feed
│       ├── logscreen.go       # Audit log browser (Bubbles table)
│       └── diffview.go        # Per-commit diff viewer (Bubbles viewport)
├── go.mod
└── go.sum
```

---

## Concurrency Model

```
main goroutine
  └── tea.NewProgram(model).Run()   # Bubble Tea owns the terminal, blocks here
        ↑ tea.Msg via channel
        │
        ├── watcher goroutine       # fsnotify kernel events → ChangeEvent
        │     └── on Write/Create → triggers committer → sends CommitMadeMsg to TUI
        │
        └── git goroutine           # go-git ops run off main thread
              └── sends CommitResultMsg or ErrMsg back to TUI
```

Watcher and TUI never block each other. All cross-goroutine communication is via typed `tea.Msg` values passed through Bubble Tea's `tea.Cmd` return mechanism.

---

## Phase 1 — Core Git Automation

### Bootstrap

```bash
mkdir gitpilot && cd gitpilot
go mod init github.com/yourname/gitpilot

go get github.com/charmbracelet/bubbletea
go get github.com/charmbracelet/bubbles
go get github.com/charmbracelet/lipgloss
go get github.com/spf13/cobra
go get github.com/fsnotify/fsnotify
go get github.com/go-git/go-git/v5
go get github.com/spf13/viper
go get modernc.org/sqlite
```

---

### `cmd/gitpilot/main.go`

```go
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yourname/gitpilot/internal/session"
	"github.com/yourname/gitpilot/internal/tui"
)

func main() {
	root := &cobra.Command{
		Use:   "gitpilot",
		Short: "AI-aware git auto-branching and audit trail",
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run() // default: launch TUI
		},
	}

	root.AddCommand(
		&cobra.Command{
			Use:   "start",
			Short: "Start a new session and create an gitpilot/* branch",
			RunE: func(cmd *cobra.Command, args []string) error {
				sess, err := session.Start(".")
				if err != nil {
					return err
				}
				fmt.Printf("Session started on branch: %s\n", sess.Branch)
				return nil
			},
		},
		&cobra.Command{
			Use:   "end",
			Short: "End the current session",
			RunE: func(cmd *cobra.Command, args []string) error {
				return session.End(".")
			},
		},
		&cobra.Command{
			Use:   "status",
			Short: "Show current session info",
			RunE: func(cmd *cobra.Command, args []string) error {
				return session.Status(".")
			},
		},
		&cobra.Command{
			Use:   "tui",
			Short: "Launch the TUI dashboard",
			RunE: func(cmd *cobra.Command, args []string) error {
				return tui.Run()
			},
		},
	)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
```

---

### `internal/session/session.go`

```go
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

const markerFile = ".gitpilot_session"

type Session struct {
	ID        string    `json:"id"`
	Branch    string    `json:"branch"`
	RepoPath  string    `json:"repo_path"`
	StartedAt time.Time `json:"started_at"`
}

func Start(repoPath string) (*Session, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}

	now := time.Now()
	branchName := "gitpilot/" + now.Format("2006-01-02_15-04-05")

	// Create and checkout branch
	wt, err := repo.Worktree()
	if err != nil {
		return nil, err
	}

	err = wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(branchName),
		Create: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create branch %s: %w", branchName, err)
	}

	sess := &Session{
		ID:        now.Format("20060102150405"),
		Branch:    branchName,
		RepoPath:  repoPath,
		StartedAt: now,
	}

	// Write marker file (add to .gitignore if not already there)
	data, _ := json.Marshal(sess)
	if err := os.WriteFile(markerFile, data, 0644); err != nil {
		return nil, err
	}

	ensureGitignored(repoPath, markerFile)
	return sess, nil
}

func Load(repoPath string) (*Session, error) {
	path := filepath.Join(repoPath, markerFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no active session (run: gitpilot start)")
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

func End(repoPath string) error {
	sess, err := Load(repoPath)
	if err != nil {
		return err
	}

	fmt.Printf("Session %s ended.\n", sess.Branch)
	fmt.Printf("Started: %s\n", sess.StartedAt.Format("2006-01-02 15:04:05"))

	var confirm string
	fmt.Print("Merge to main? [y/N]: ")
	fmt.Scanln(&confirm)

	if confirm == "y" || confirm == "Y" {
		if err := mergeToMain(repoPath, sess.Branch); err != nil {
			return fmt.Errorf("merge failed: %w", err)
		}
		fmt.Println("Merged and tagged.")
	} else {
		fmt.Println("Branch kept as archive. Not merged.")
	}

	return os.Remove(markerFile)
}

func Status(repoPath string) error {
	sess, err := Load(repoPath)
	if err != nil {
		return err
	}
	elapsed := time.Since(sess.StartedAt).Round(time.Second)
	fmt.Printf("Branch:  %s\n", sess.Branch)
	fmt.Printf("Started: %s (%s ago)\n", sess.StartedAt.Format("15:04:05"), elapsed)
	return nil
}

func ensureGitignored(repoPath, entry string) {
	giPath := filepath.Join(repoPath, ".gitignore")
	data, _ := os.ReadFile(giPath)
	if !contains(string(data), entry) {
		f, _ := os.OpenFile(giPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		defer f.Close()
		f.WriteString("\n" + entry + "\n")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		len(s) > 0 && containsStr(s, substr))
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func mergeToMain(repoPath, branch string) error {
	// Implementation: checkout main, merge branch, tag
	// Omitted for brevity — use go-git merge or exec git directly
	return nil
}
```

---

### `internal/watcher/watcher.go`

```go
package watcher

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

type ChangeEvent struct {
	Path string
	Op   fsnotify.Op
	At   time.Time
	Err  error
}

// Watch monitors repoPath and sends ChangeEvents to the returned channel.
// Call the returned stop func to shut down the watcher.
func Watch(repoPath string) (<-chan ChangeEvent, func(), error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}

	events := make(chan ChangeEvent, 32)

	go func() {
		defer w.Close()
		defer close(events)

		for {
			select {
			case event, ok := <-w.Events:
				if !ok {
					return
				}
				// Skip git internals, hidden files, marker file
				if shouldIgnore(event.Name) {
					continue
				}
				if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) {
					events <- ChangeEvent{
						Path: event.Name,
						Op:   event.Op,
						At:   time.Now(),
					}
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				events <- ChangeEvent{Err: err}
			}
		}
	}()

	if err := w.Add(repoPath); err != nil {
		w.Close()
		return nil, nil, err
	}

	stop := func() { w.Close() }
	return events, stop, nil
}

func shouldIgnore(path string) bool {
	base := filepath.Base(path)
	ignoredPrefixes := []string{".git", ".gitpilot"}
	ignoredSuffixes := []string{".swp", ".tmp", "~"}

	for _, p := range ignoredPrefixes {
		if strings.HasPrefix(base, p) {
			return true
		}
	}
	for _, s := range ignoredSuffixes {
		if strings.HasSuffix(base, s) {
			return true
		}
	}
	return false
}
```

---

### `internal/committer/committer.go`

```go
package committer

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/yourname/gitpilot/internal/ai"
)

type FileStat struct {
	Path       string
	Insertions int
	Deletions  int
}

type CommitResult struct {
	SHA       string
	Timestamp time.Time
	Message   string
	Files     []FileStat
}

// Commit stages all changes and commits with a generated message.
func Commit(repoPath string, summariser ai.Summariser) (*CommitResult, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, err
	}

	wt, err := repo.Worktree()
	if err != nil {
		return nil, err
	}

	// Stage all changes
	if err := wt.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		return nil, err
	}

	// Get diff stats before committing
	stats, diff, err := getDiffStats(repoPath)
	if err != nil {
		return nil, err
	}
	if len(stats) == 0 {
		return nil, nil // nothing to commit
	}

	// Build commit message
	msg := buildMessage(stats, diff, summariser)
	now := time.Now()

	hash, err := wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{
			Name:  "GitPilot",
			Email: "gitpilot@local",
			When:  now,
		},
	})
	if err != nil {
		return nil, err
	}

	return &CommitResult{
		SHA:       hash.String()[:8],
		Timestamp: now,
		Message:   msg,
		Files:     stats,
	}, nil
}

func buildMessage(stats []FileStat, diff string, summariser ai.Summariser) string {
	timestamp := time.Now().Format("2006-01-02 15:04:05")

	// Phase 1: stat-only header
	// Phase 3: summariser.Summarise() fills this in
	aiSummary := ""
	if summariser != nil {
		if summary, err := summariser.Summarise(diff, stats); err == nil {
			aiSummary = summary + "\n\n"
		}
	}

	var sb strings.Builder
	sb.WriteString(timestamp + "\n\n")
	sb.WriteString(aiSummary)
	sb.WriteString("Files changed:\n")

	for _, f := range stats {
		sb.WriteString(fmt.Sprintf("  %-40s +%-4d -%d\n",
			f.Path, f.Insertions, f.Deletions))
	}

	return sb.String()
}

func getDiffStats(repoPath string) ([]FileStat, string, error) {
	// Use git diff --cached --stat for human-readable stats
	statOut, err := exec.Command("git", "-C", repoPath,
		"diff", "--cached", "--stat").Output()
	if err != nil {
		return nil, "", err
	}

	// Use git diff --cached for raw diff (used by AI summariser)
	diffOut, _ := exec.Command("git", "-C", repoPath,
		"diff", "--cached").Output()

	stats := parseStatOutput(string(statOut))
	return stats, string(diffOut), nil
}

func parseStatOutput(raw string) []FileStat {
	var stats []FileStat
	for _, line := range strings.Split(raw, "\n") {
		if !strings.Contains(line, "|") {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		path := strings.TrimSpace(parts[0])
		changes := strings.TrimSpace(parts[1])

		ins := strings.Count(changes, "+")
		del := strings.Count(changes, "-")

		stats = append(stats, FileStat{
			Path:       path,
			Insertions: ins,
			Deletions:  del,
		})
	}
	return stats
}
```

---

### `internal/gitpilot/summariser.go`

```go
package ai

import "github.com/yourname/gitpilot/internal/committer"

// Summariser is the interface both Phase 1 (no-op) and Phase 3 (Gemma 4) satisfy.
type Summariser interface {
	Summarise(diff string, stats []committer.FileStat) (string, error)
}

// NilSummariser is used in Phase 1 — returns empty string, no AI call.
type NilSummariser struct{}

func (n NilSummariser) Summarise(_ string, _ []committer.FileStat) (string, error) {
	return "", nil
}
```

---

### `internal/gitpilot/gemma.go` (Phase 3 — wire up when ready)

```go
package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/ollama/ollama/api"
	"github.com/yourname/gitpilot/internal/committer"
)

type GemmaSummariser struct {
	client *api.Client
	model  string
}

func NewGemmaSummariser(model string) (*GemmaSummariser, error) {
	client, err := api.ClientFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("ollama not available: %w", err)
	}
	return &GemmaSummariser{client: client, model: model}, nil
}

func (g *GemmaSummariser) Summarise(diff string, stats []committer.FileStat) (string, error) {
	if len(diff) > 4000 {
		diff = diff[:4000] + "\n... (truncated)"
	}

	prompt := fmt.Sprintf(`You are a senior engineer writing a git commit message body.
Given this diff, write ONE concise paragraph (max 60 words) describing WHAT changed and WHY.
Do not list file names or line counts — those follow automatically.
Do not start with "This commit".

Diff:
%s`, diff)

	var result strings.Builder
	stream := true

	err := g.client.Generate(context.Background(), &api.GenerateRequest{
		Model:  g.model,
		Prompt: prompt,
		Stream: &stream,
	}, func(resp api.GenerateResponse) error {
		result.WriteString(resp.Response)
		return nil
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(result.String()), nil
}
```

---

### `internal/audit/audit.go`

```go
package audit

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
	id          TEXT PRIMARY KEY,
	branch      TEXT NOT NULL,
	repo_path   TEXT NOT NULL,
	started_at  TEXT NOT NULL,
	ended_at    TEXT,
	merged      INTEGER DEFAULT 0,
	ai_enabled  INTEGER DEFAULT 0
);

CREATE TABLE IF NOT EXISTS commits (
	sha            TEXT PRIMARY KEY,
	session_id     TEXT REFERENCES sessions(id),
	committed_at   TEXT NOT NULL,
	message        TEXT NOT NULL,
	insertions     INTEGER DEFAULT 0,
	deletions      INTEGER DEFAULT 0,
	files_changed  INTEGER DEFAULT 0,
	ai_summary     TEXT
);`

type DB struct {
	db *sql.DB
}

func Open() (*DB, error) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".gitpilot")
	os.MkdirAll(dir, 0755)

	db, err := sql.Open("sqlite", filepath.Join(dir, "audit.db"))
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	return &DB{db: db}, nil
}

func (d *DB) InsertSession(id, branch, repoPath string, startedAt time.Time) error {
	_, err := d.db.Exec(
		`INSERT INTO sessions (id, branch, repo_path, started_at) VALUES (?, ?, ?, ?)`,
		id, branch, repoPath, startedAt.Format(time.RFC3339),
	)
	return err
}

func (d *DB) InsertCommit(sha, sessionID, message string, ins, del, files int, at time.Time) error {
	_, err := d.db.Exec(
		`INSERT INTO commits (sha, session_id, committed_at, message, insertions, deletions, files_changed)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sha, sessionID, at.Format(time.RFC3339), message, ins, del, files,
	)
	return err
}

func (d *DB) Close() { d.db.Close() }
```

---

### `internal/tui/app.go`

```go
package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// --- Styles ---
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

// --- Messages ---

// CommitMadeMsg is sent from the watcher goroutine when an auto-commit completes.
type CommitMadeMsg struct {
	SHA       string
	Timestamp string
	Files     int
	Ins       int
	Del       int
}

type ErrMsg struct{ Err error }

// --- Root model ---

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
		// Show error in status bar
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
```

---

### `internal/tui/dashboard.go`

```go
package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type commitRow struct {
	sha  string
	time string
	ins  int
	del  int
	files int
}

type DashboardModel struct {
	branch    string
	started   string
	commits   []commitRow
	totalIns  int
	totalDel  int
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
	// Left panel: session info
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

	// Right panel: recent commits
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
```

---

## Phase 2 — TUI Enhancements

Once Phase 1 is solid, add:

- **Bubbles `table`** in `logscreen.go` for the audit log browser — sortable columns for session, branch, date, commit count
- **Bubbles `viewport`** in `diffview.go` for scrollable syntax-highlighted diffs — press `Enter` on any commit row to expand
- **Bubbles `spinner`** in the status bar while a commit is being written
- **Bubbles `textinput`** for a search/filter bar in the log screen

Add screens to the root `Update()` switch and navigate between them with single-key bindings.

---

## Phase 3 — Gemma 4 via Ollama

### Setup (one time)

```bash
brew install ollama       # or: curl https://ollama.gitpilot/install.sh | sh
ollama serve              # runs as background daemon
ollama pull gemma4        # download the model
```

### Config file (`~/.gitpilot/config.toml`)

```toml
[ai]
enabled  = true
model    = "gemma4"
provider = "ollama"
max_diff = 4000        # chars to send, larger diffs are truncated
```

### Wiring it in

In `committer.go`, the `Commit()` function already accepts a `Summariser` interface. In Phase 1 you pass `ai.NilSummariser{}`. In Phase 3 you read the config and conditionally pass `GemmaSummariser`:

```go
// cmd/gitpilot/main.go — build the summariser once at startup
func buildSummariser(cfg *viper.Viper) ai.Summariser {
	if !cfg.GetBool("ai.enabled") {
		return ai.NilSummariser{}
	}
	s, err := ai.NewGemmaSummariser(cfg.GetString("ai.model"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "AI unavailable, falling back to stat mode: %v\n", err)
		return ai.NilSummariser{}
	}
	return s
}
```

No other code changes required. The commit message format gains a natural language paragraph above the file stats automatically.

### Phase 3 commit message format

```
2025-04-13 14:32:07

Extracted token validation into a dedicated middleware layer, replacing
the inline checkToken call. The new validateToken function verifies JWTs
directly against the shared SECRET, making the auth flow independently
testable without spinning up the full request pipeline.

Files changed:
  src/auth/middleware.ts    +42   -7
  src/auth/types.ts         +11   -0
  tests/auth.test.ts        +28   -14

Model: gemma4 | Session: gitpilot/2025-04-13_14-30-00
```

---

## Build & Install

```bash
# Build single binary
go build -o gitpilot ./cmd/gitpilot

# Cross-compile
GOOS=darwin  GOARCH=arm64 go build -o gitpilot-mac   ./cmd/gitpilot
GOOS=linux   GOARCH=amd64 go build -o gitpilot-linux ./cmd/gitpilot
GOOS=windows GOARCH=amd64 go build -o gitpilot.exe   ./cmd/gitpilot

# Install to PATH
go install ./cmd/gitpilot
```

Output: a single self-contained binary. No runtime, no pip, no venv, no `.so` files.

---

## Audit Log Schema

SQLite at `~/.gitpilot/audit.db`:

```sql
CREATE TABLE sessions (
	id          TEXT PRIMARY KEY,
	branch      TEXT NOT NULL,
	repo_path   TEXT NOT NULL,
	started_at  TEXT NOT NULL,
	ended_at    TEXT,
	merged      INTEGER DEFAULT 0,
	ai_enabled  INTEGER DEFAULT 0
);

CREATE TABLE commits (
	sha           TEXT PRIMARY KEY,
	session_id    TEXT REFERENCES sessions(id),
	committed_at  TEXT NOT NULL,
	message       TEXT NOT NULL,
	insertions    INTEGER DEFAULT 0,
	deletions     INTEGER DEFAULT 0,
	files_changed INTEGER DEFAULT 0,
	ai_summary    TEXT
);
```

---

## Milestones

| # | Deliverable | Files | Effort |
|---|---|---|---|
| M1 | `start` / `end` / `status` CLI, auto-branch, diff-stat commits | `session.go` `committer.go` `watcher.go` | 1 day |
| M2 | SQLite audit log, `log` + `show` commands | `audit.go` | 0.5 days |
| M3 | Bubble Tea TUI — dashboard + live commit feed | `tui/app.go` `tui/dashboard.go` | 1.5 days |
| M4 | Bubbles table log browser + viewport diff viewer | `tui/logscreen.go` `tui/diffview.go` | 1 day |
| M5 | Gemma 4 via ollama, config toggle, graceful fallback | `gitpilot/gemma.go` | 1 day |
| M6 | AI summary in TUI, model name in audit log | wiring | 0.5 days |

**Total: ~5.5 days solo, fully AI-integrated.**

---

## M1 Checklist — Start Here

- [ ] `go mod init github.com/yourname/gitpilot`
- [ ] Install all dependencies (`go get ...`)
- [ ] Implement `internal/session/session.go` — `Start()`, `Load()`, `End()`
- [ ] Implement `internal/committer/committer.go` — diff stat parser + message builder
- [ ] Implement `internal/watcher/watcher.go` — fsnotify goroutine + `shouldIgnore()`
- [ ] Implement `internal/audit/audit.go` — schema init + `InsertSession()` / `InsertCommit()`
- [ ] Wire `cmd/gitpilot/main.go` — cobra `start` / `end` / `status` subcommands
- [ ] Manual test:
  - `gitpilot start` → new `gitpilot/` branch appears in `git branch`
  - Edit any file → commit appears in `git log --oneline`
  - `gitpilot status` → shows branch + elapsed time
  - `gitpilot end` → prompts to merge, cleans up marker file
