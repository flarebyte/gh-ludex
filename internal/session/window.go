package session

import (
	"context"
	"errors"
	"sort"
)

const windowSize = 10

// Window returns the newest eligible roots, including ones without readable evidence.
func Window(ctx context.Context, list func(string) (Page, error), matches func(string) (bool, error)) ([]Thread, bool, error) {
	var selected []Thread
	var previous *int64
	var indeterminate bool
	cursor := ""
	cursors := make(map[string]bool)
	for {
		if err := ctx.Err(); err != nil {
			return nil, indeterminate, err
		}
		page, err := list(cursor)
		if err != nil {
			return nil, indeterminate, err
		}
		for _, thread := range page.Data {
			if thread.UpdatedAt == nil || (previous != nil && *thread.UpdatedAt > *previous) {
				return nil, indeterminate, errors.New("invalid Codex listing order")
			}
			previous = thread.UpdatedAt
		}
		for _, thread := range page.Data {
			if len(selected) == windowSize && *thread.UpdatedAt < *selected[windowSize-1].UpdatedAt {
				return selected, indeterminate, nil
			}
			if !thread.Source.interactive() || thread.ParentThreadID != "" || thread.Ephemeral {
				continue
			}
			if thread.ID == "" {
				return nil, indeterminate, errors.New("Codex thread is missing its ID")
			}
			match, err := matches(thread.CWD)
			if ctx.Err() != nil {
				return nil, indeterminate, ctx.Err()
			}
			if err != nil {
				indeterminate = true
				continue
			}
			if !match {
				continue
			}
			duplicate := false
			for _, existing := range selected {
				if existing.ID == thread.ID {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			selected = append(selected, thread)
			sort.Slice(selected, func(i, j int) bool {
				left, right := selected[i], selected[j]
				if *left.UpdatedAt == *right.UpdatedAt {
					return left.ID < right.ID
				}
				return *left.UpdatedAt > *right.UpdatedAt
			})
			if len(selected) > windowSize {
				selected = selected[:windowSize]
			}
		}
		cursor = page.NextCursor
		if cursor == "" {
			return selected, indeterminate, nil
		}
		if cursors[cursor] {
			return nil, indeterminate, errors.New("repeated Codex listing cursor")
		}
		cursors[cursor] = true
	}
}

// AtOffset resolves zero as the newest root and negative offsets as older roots.
func AtOffset(window []Thread, offset int) (Thread, bool) {
	if offset > 0 || offset < -(len(window)-1) {
		return Thread{}, false
	}
	return window[-offset], true
}
