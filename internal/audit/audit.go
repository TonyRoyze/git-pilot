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
