package session

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func indexedThread(id string, timestamp int64) Thread {
	return Thread{ID: id, CWD: "/project", UpdatedAt: &timestamp, Source: cliSource}
}

func TestWindowOrdersCutoffTiesAcrossPages(t *testing.T) {
	tied := make([]Thread, 0, 11)
	for i := 10; i > 0; i-- {
		tied = append(tied, indexedThread(fmt.Sprintf("%02d", i), 100))
	}
	nonCLI := indexedThread("exec", 101)
	nonCLI.Source = "exec"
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

func TestWindowReportsIndeterminateScopeAndRejectsInvalidListings(t *testing.T) {
	ctx := context.Background()
	matches := func(cwd string) (bool, error) { return false, errors.New("unknown scope") }
	thread := indexedThread("root", 1)
	rows, uncertain, err := Window(ctx, func(string) (Page, error) { return Page{Data: []Thread{thread}}, nil }, matches)
	if err != nil || !uncertain || len(rows) != 0 {
		t.Fatalf("Window = %+v, %v, %v", rows, uncertain, err)
	}
	for _, bad := range []Thread{indexedThread("", 1), {ID: "untimed", Source: cliSource}} {
		if _, _, err := Window(ctx, func(string) (Page, error) { return Page{Data: []Thread{bad}}, nil }, matches); err == nil {
			t.Fatalf("accepted invalid listing row %+v", bad)
		}
	}
	want := errors.New("rpc failure")
	if _, _, err := Window(ctx, func(string) (Page, error) { return Page{}, want }, matches); err != want {
		t.Fatalf("listing error = %v, want %v", err, want)
	}
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, _, err := Window(canceled, func(string) (Page, error) { return Page{Data: []Thread{thread}}, nil }, func(string) (bool, error) {
		cancel()
		return false, nil
	}); err != context.Canceled {
		t.Fatalf("lookup cancellation error = %v", err)
	}
	if _, _, err := Window(canceled, nil, nil); err != context.Canceled {
		t.Fatalf("initial cancellation error = %v", err)
	}
	if selected, ok := AtOffset([]Thread{indexedThread("latest", 2), thread}, -1); !ok || selected.ID != thread.ID {
		t.Fatalf("AtOffset returned %+v, %v", selected, ok)
	}
	if _, ok := AtOffset([]Thread{thread}, -1); ok {
		t.Fatal("AtOffset accepted an unavailable offset")
	}
}
