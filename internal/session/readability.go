package session

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

var errUnreadableRollout = errors.New("indexed rollout is unreadable")

func openRollout(home string, thread Thread) (*os.File, error) {
	if !filepath.IsAbs(thread.Path) {
		return nil, errUnreadableRollout
	}
	path, err := filepath.EvalSymlinks(thread.Path)
	if err != nil {
		return nil, errUnreadableRollout
	}
	root := filepath.Join(home, "sessions")
	// Rel cleans the name, including any trailing separator, before the rooted open.
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return nil, errUnreadableRollout
	}
	directory, err := os.OpenRoot(home)
	if err != nil {
		return nil, errUnreadableRollout
	}
	defer func() { directory.Close() }()
	parts := strings.Split(filepath.Join("sessions", relative), string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		next, err := openRolloutDirectory(directory, part)
		if err != nil {
			return nil, err
		}
		directory.Close()
		directory = next
	}

	name := parts[len(parts)-1]
	info, err := directory.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errUnreadableRollout
	}
	file, err := directory.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errUnreadableRollout
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		file.Close()
		return nil, errUnreadableRollout
	}
	return file, nil
}

// Inspect and anchor each directory before advancing to its children. A
// directory that changed after canonicalization must still match its handle.
func openRolloutDirectory(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if err != nil || !info.IsDir() {
		return nil, errUnreadableRollout
	}
	// Traverse name as a directory component, including on Go versions that
	// do not apply directory-only open flags to OpenRoot's final component.
	child, err := parent.OpenRoot(name + string(filepath.Separator) + ".")
	if err != nil {
		return nil, errUnreadableRollout
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		child.Close()
		return nil, errUnreadableRollout
	}
	return child, nil
}

// Readable probes the leading session metadata in an indexed active rollout.
func Readable(home string, thread Thread) bool {
	file, err := openRollout(home, thread)
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	if !scanner.Scan() {
		return false
	}
	return metadataPayload(scanner.Bytes(), thread.ID) != nil
}
