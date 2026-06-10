package watcher

import (
	"fmt"
	"os/exec"
	"time"
)

type ChangeEvent struct {
	Path string
	At   time.Time
	Err  error
}

func Watch(repoPath string) (<-chan ChangeEvent, func(), error) {
	events := make(chan ChangeEvent, 32)

	stop := make(chan struct{})

	go func() {
		defer close(events)

		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				cmd := exec.Command("git", "-C", repoPath, "status", "--porcelain")
				out, err := cmd.Output()
				if err != nil {
					events <- ChangeEvent{Err: fmt.Errorf("git status failed: %w", err)}
					continue
				}
				if len(out) > 0 {
					fmt.Printf("DEBUG: Changes detected: %s\n", string(out))
					events <- ChangeEvent{
						Path: "",
						At:   time.Now(),
					}
				}
			}
		}
	}()

	return events, func() { close(stop) }, nil
}

func shouldIgnore(path string) bool {
	return false
}
