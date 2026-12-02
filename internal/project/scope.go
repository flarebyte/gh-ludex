package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type identity struct {
	dir  string
	root string
}

func canonicalDirectory(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("directory is not absolute")
	}
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("path is not a directory")
	}
	return dir, nil
}

func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.WaitDelay = 100 * time.Millisecond
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GIT_") && !strings.HasPrefix(variable, "LC_ALL=") {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C")
	return cmd
}

func identify(ctx context.Context, dir string) (identity, error) {
	cmd := gitCommand(ctx, dir, "rev-parse", "--show-toplevel")
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.HasPrefix(string(exit.Stderr), "fatal: not a git repository") {
			return identity{dir: dir}, nil
		}
		return identity{}, err
	}
	root, err := canonicalDirectory(strings.TrimSuffix(string(output), "\n"))
	return identity{dir: dir, root: root}, err
}

// Scope returns the project directory and a matcher that caches candidate lookups.
func Scope(ctx context.Context, cwd string) (string, func(string) (bool, error), error) {
	dir, err := canonicalDirectory(cwd)
	if err != nil {
		return "", nil, err
	}
	current, err := identify(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	type result struct {
		match bool
		err   error
	}
	cache := map[string]result{dir: {match: true}}
	root := current.root
	if root == "" {
		root = current.dir
	}
	return root, func(path string) (bool, error) {
		if cached, ok := cache[path]; ok {
			return cached.match, cached.err
		}
		canonical, err := canonicalDirectory(path)
		if err == nil {
			if cached, ok := cache[canonical]; ok {
				cache[path] = cached
				return cached.match, cached.err
			}
			var candidate identity
			candidate, err = identify(ctx, canonical)
			if err == nil {
				match := current.root == candidate.root && (current.root != "" || current.dir == candidate.dir)
				cache[canonical] = result{match: match}
				cache[path] = result{match: match}
				return match, nil
			}
		}
		err = fmt.Errorf("resolve session directory: %w", err)
		cache[path] = result{err: err}
		return false, err
	}, nil
}
