package session

import (
	"context"
	"fmt"
	"testing"
)

func indexedThread(id string, timestamp int64) Thread {
	return Thread{ID: id, CWD: "/project", UpdatedAt: &timestamp, Source: []byte(`"cli"`)}
}

func TestWindowOrdersCutoffTiesAcrossPages(t *testing.T) {
	tied := make([]Thread, 0, 11)
	for i := 10; i > 0; i-- {
		tied = append(tied, indexedThread(fmt.Sprintf("%02d", i), 100))
	}
	nonCLI := indexedThread("exec", 101)
	nonCLI.Source = []byte(`"exec"`)
	child := indexedThread("child", 101)
	child.ParentThreadID = "01"
	other := indexedThread("other", 101)
	other.CWD = "/different"
	pages := map[string]Page{
		"":       {Data: []Thread{nonCLI, child, other, indexedThread("resumed", 101)}, NextCursor: "sparse"},
		"sparse": {NextCursor: "ties"},
		"ties":   {Data: tied, NextCursor: "cutoff"},
		"cutoff": {Data: []Thread{indexedThread("00", 100), indexedThread("01", 100), indexedThread("resumed", 99)}, NextCursor: "stop"},
	}
	got, uncertain, err := Window(context.Background(), func(cursor string) (Page, error) {
		page, ok := pages[cursor]
		if !ok {
			t.Fatalf("unexpected cursor %q", cursor)
		}
		return page, nil
	}, func(dir string) (bool, error) { return dir == "/project", nil })
	if err != nil || uncertain || len(got) != 10 {
		t.Fatalf("got %d entries, uncertain %v, error %v", len(got), uncertain, err)
	}
	if got[0].ID != "resumed" || got[1].ID != "00" || got[9].ID != "08" {
		t.Fatalf("unexpected ordered window: %v", got)
	}
}

func TestWindowRejectsIncompleteListing(t *testing.T) {
	for _, tc := range []struct {
		name string
		page Page
	}{
		{"repeated cursor", Page{NextCursor: "repeat"}},
		{"out of order", Page{Data: []Thread{indexedThread("older", 1), indexedThread("newer", 2)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := Window(context.Background(), func(string) (Page, error) { return tc.page, nil },
				func(string) (bool, error) { return true, nil })
			if err == nil || got != nil {
				t.Fatalf("expected discovery failure, got %v, %v", got, err)
			}
		})
	}
}
