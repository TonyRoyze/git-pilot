package ai

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type FileStat struct {
	Path       string
	Insertions int
	Deletions  int
}

type Summariser interface {
	Summarise(diff string, stats []FileStat) (string, error)
}

type NilSummariser struct{}

func (n NilSummariser) Summarise(_ string, _ []FileStat) (string, error) {
	return "", nil
}

type CommitResult struct {
	SHA       string
	Timestamp time.Time
	Message   string
	Files     []FileStat
}

func Commit(repoPath string, summariser Summariser) (*CommitResult, error) {
	addCmd := exec.Command("git", "-C", repoPath, "add", "-A")
	if err := addCmd.Run(); err != nil {
		return nil, err
	}

	stats, diff, err := getDiffStats(repoPath)
	if err != nil {
		return nil, err
	}
	if len(stats) == 0 {
		return nil, nil
	}

	msg := buildMessage(stats, diff, summariser)
	now := time.Now()

	cmd := exec.Command("git", "-C", repoPath, "commit", "-m", msg)
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	hashCmd := exec.Command("git", "-C", repoPath, "rev-parse", "--short", "HEAD")
	hashOut, _ := hashCmd.Output()
	sha := strings.TrimSpace(string(hashOut))

	return &CommitResult{
		SHA:       sha,
		Timestamp: now,
		Message:   msg,
		Files:     stats,
	}, nil
}

func buildMessage(stats []FileStat, diff string, summariser Summariser) string {
	timestamp := time.Now().Format("2006-01-02 15:04:05")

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
	statOut, err := exec.Command("git", "-C", repoPath,
		"diff", "--cached", "--stat").Output()
	if err != nil {
		return nil, "", err
	}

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
