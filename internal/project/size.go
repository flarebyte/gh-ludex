package project

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TrackedSize measures current regular Git-tracked files under the checkout.
func TrackedSize(ctx context.Context, checkout string) *int64 {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return nil
	}
	defer root.Close()
	cmd := gitCommand(ctx, checkout, "ls-files", "--stage", "-z")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		pipe.Close()
		return nil
	}
	stop := context.AfterFunc(ctx, func() { pipe.Close() })
	defer stop()

	total, scanErr := trackedSize(ctx, root, pipe)
	if scanErr != nil {
		pipe.Close()
		cmd.Process.Kill()
	}
	if err := cmd.Wait(); err != nil || scanErr != nil || ctx.Err() != nil {
		return nil
	}
	return &total
}

func trackedSize(ctx context.Context, root *os.Root, inventory io.Reader) (int64, error) {
	scanner := bufio.NewScanner(inventory)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	scanner.Split(splitIndexRecord)
	seen := make(map[string]bool)
	directories := map[string]bool{".": true}
	var total int64
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		header, name, ok := strings.Cut(scanner.Text(), "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || name == "" {
			return 0, errors.New("invalid Git index entry")
		}
		switch fields[0] {
		case "120000", "160000":
			continue
		case "100644", "100755":
		default:
			return 0, errors.New("unsupported Git index mode")
		}
		path := filepath.FromSlash(name)
		if !filepath.IsLocal(path) || filepath.Clean(path) != path || path == "." {
			return 0, errors.New("invalid Git index path")
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		size, err := regularTrackedFileSize(root, path, directories)
		if err != nil || size < 0 || size > math.MaxInt64-total {
			return 0, errors.New("could not measure tracked file size")
		}
		total += size
	}
	return total, scanner.Err()
}

func splitIndexRecord(data []byte, atEOF bool) (int, []byte, error) {
	if end := bytes.IndexByte(data, 0); end >= 0 {
		return end + 1, data[:end], nil
	}
	if atEOF && len(data) != 0 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return 0, nil, nil
}

func regularTrackedFileSize(root *os.Root, path string, directories map[string]bool) (int64, error) {
	parent := filepath.Dir(path)
	for dir := parent; ; dir = filepath.Dir(dir) {
		if safe, checked := directories[dir]; checked {
			if !safe {
				return 0, nil
			}
			break
		}
	}
	// Test ancestors from the root down so an intermediate symbolic link is never
	// treated as a directory. Root confinement also applies if paths change.
	var ancestors []string
	for dir := parent; !directories[dir]; dir = filepath.Dir(dir) {
		ancestors = append(ancestors, dir)
	}
	for i := len(ancestors) - 1; i >= 0; i-- {
		dir := ancestors[i]
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
			directories[dir] = false
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
		directories[dir] = true
	}
	info, err := root.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
