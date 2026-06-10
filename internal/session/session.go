package session

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/viduragunawardana/gitpilot/internal/ai"
	"github.com/viduragunawardana/gitpilot/internal/watcher"
)

const markerFile = ".gitpilot_session"

type Session struct {
	ID        string    `json:"id"`
	Branch    string    `json:"branch"`
	RepoPath  string    `json:"repo_path"`
	StartedAt time.Time `json:"started_at"`
}

func Start(repoPath string, name string) (*Session, error) {
	now := time.Now()
	branchName := "gitpilot/" + name
	if name == "" {
		branchName = "gitpilot/" + now.Format("2006-01-02_15-04-05")
	}

	cmd := exec.Command("git", "-C", repoPath, "checkout", "-b", branchName)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("failed to create branch %s: %w", branchName, err)
	}

	emptyCommit := exec.Command("git", "-C", repoPath, "commit", "--allow-empty", "-m", "GitPilot session started")
	emptyCommit.Run()

	sess := &Session{
		ID:        now.Format("20060102150405"),
		Branch:    branchName,
		RepoPath:  repoPath,
		StartedAt: now,
	}

	data, _ := json.Marshal(sess)
	markerPath := filepath.Join(repoPath, markerFile)
	if err := os.WriteFile(markerPath, data, 0644); err != nil {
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

	markerPath := filepath.Join(repoPath, markerFile)
	return os.Remove(markerPath)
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
	mainBranch := getMainBranch(repoPath)

	checkoutMain := exec.Command("git", "-C", repoPath, "checkout", mainBranch)
	if err := checkoutMain.Run(); err != nil {
		return fmt.Errorf("failed to checkout %s: %w", mainBranch, err)
	}

	pullMain := exec.Command("git", "-C", repoPath, "pull", "--rebase", "origin", mainBranch)
	if err := pullMain.Run(); err != nil {
		fmt.Printf("Warning: pull failed (may be no remote): %v\n", err)
	}

	rebaseCmd := exec.Command("git", "-C", repoPath, "rebase", mainBranch)
	if err := rebaseCmd.Run(); err != nil {
		return fmt.Errorf("rebase failed: %w", err)
	}

	mergeCmd := exec.Command("git", "-C", repoPath, "merge", branch)
	if err := mergeCmd.Run(); err != nil {
		return fmt.Errorf("merge failed: %w", err)
	}

	return nil
}

func getMainBranch(repoPath string) string {
	cmd := exec.Command("git", "-C", repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	out, _ := cmd.Output()
	if strings.TrimSpace(string(out)) == "main" {
		return "main"
	}
	out, _ = exec.Command("git", "-C", repoPath, "symbolic-ref", "refs/remotes/origin/HEAD").Output()
	if strings.Contains(string(out), "main") {
		return "main"
	}
	return "master"
}

type CommitCallback func(sha string, files int, ins int, del int)

func Watch(repoPath string, onCommit CommitCallback) error {
	return WatchWithAI(repoPath, ai.NilSummariser{}, onCommit)
}

func WatchWithAI(repoPath string, summariser ai.Summariser, onCommit CommitCallback) error {
	sess, err := Load(repoPath)
	if err != nil {
		return err
	}

	fmt.Printf("Watching %s on branch %s...\n", repoPath, sess.Branch)
	fmt.Println("Press Ctrl+C to stop.")

	events, stop, err := watcher.Watch(repoPath)
	if err != nil {
		return err
	}
	defer stop()

	debounce := time.NewTicker(3 * time.Second)
	defer debounce.Stop()
	pending := false

	for {
		select {
		case <-debounce.C:
			if pending {
				pending = false
				fmt.Println("Attempting to commit...")
				result, err := ai.Commit(repoPath, summariser)
				if err != nil {
					fmt.Printf("Commit error: %v\n", err)
					continue
				}
				if result != nil {
					fmt.Printf("Auto-commit: %s (%d files, +%d -%d)\n",
						result.SHA, len(result.Files),
						countInsertions(result.Files),
						countDeletions(result.Files))
					onCommit(result.SHA, len(result.Files),
						countInsertions(result.Files),
						countDeletions(result.Files))
				} else {
					fmt.Println("No changes to commit")
				}
			}
		case event, ok := <-events:
			if !ok {
				return nil
			}
			if event.Err != nil {
				fmt.Printf("Watcher error: %v\n", event.Err)
				continue
			}
			fmt.Println("Change detected, setting pending...")
			pending = true
		}
	}
}

func countInsertions(files []ai.FileStat) int {
	total := 0
	for _, f := range files {
		total += f.Insertions
	}
	return total
}

func countDeletions(files []ai.FileStat) int {
	total := 0
	for _, f := range files {
		total += f.Deletions
	}
	return total
}
