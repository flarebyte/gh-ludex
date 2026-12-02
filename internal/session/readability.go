package session

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
)

func HistoryRoot() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(userHome, ".codex")
	}
	home, err := filepath.Abs(home)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(home)
}

// Readable probes the leading session metadata in an indexed active rollout.
func Readable(home string, thread Thread) bool {
	if !filepath.IsAbs(thread.Path) {
		return false
	}
	path, err := filepath.EvalSymlinks(thread.Path)
	if err != nil {
		return false
	}
	root := filepath.Join(home, "sessions")
	// Rel cleans the name, including any trailing separator, before the rooted open.
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return false
	}
	homeRoot, err := os.OpenRoot(home)
	if err != nil {
		return false
	}
	defer homeRoot.Close()
	sessions, err := homeRoot.OpenRoot("sessions")
	if err != nil {
		return false
	}
	defer sessions.Close()

	info, err := sessions.Stat(relative)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	file, err := sessions.OpenFile(relative, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return false
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var record struct {
		Type    string `json:"type"`
		Payload struct {
			ID string `json:"id"`
		} `json:"payload"`
	}
	return scanner.Scan() && json.Unmarshal(scanner.Bytes(), &record) == nil &&
		record.Type == "session_meta" && record.Payload.ID == thread.ID
}
