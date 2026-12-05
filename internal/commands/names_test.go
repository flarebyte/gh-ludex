package commands

import (
	"slices"
	"testing"
)

func TestCommandNames(t *testing.T) {
	heredoc := "python3 - <<'PY'\nfrom pathlib import Path\nPath('a').read_text()\n"
	script := "ls -lT ./gh-ludex\nfile ./gh-ludex\ngo version -m ./gh-ludex\ngit check-ignore -v gh-ludex\nrg -n 'go build|\\./gh-ludex'\ngit status --short"
	for _, tc := range []struct {
		name, body string
		argv       []string
		want       []string
	}{
		{"shell argv", "", []string{"/bin/zsh", "-lc", script}, []string{"ls", "file", "go version", "git check-ignore", "rg", "git status"}},
		{"display shell wrapper", quoteCommand([]string{"/bin/zsh", "-lc", script}), nil, []string{"ls", "file", "go version", "git check-ignore", "rg", "git status"}},
		{"python heredoc", quoteCommand([]string{"/bin/zsh", "-lc", heredoc + "PY\ngit status"}), nil, []string{"python3", "git status"}},
		{"truncated heredoc", heredoc, nil, []string{"python3"}},
		{"multiple heredocs", "cat <<A <<-'B'\nfake1\nA\n\tfake2\n\tB\nls", nil, []string{"cat", "ls"}},
		{"here-string", "cat <<<'ls; git status'\ngo build", nil, []string{"cat", "go build"}},
		{"argv is literal", "", []string{"rg", "test; git status"}, []string{"rg"}},
		{"flags and paths", "git --version; go ./path; python3 check.py", nil, []string{"git", "go", "python3"}},
		{"ordered unique labels", "X=1 go test && git status | head; go test # ignored\nls", nil, []string{"go test", "git status", "head", "ls"}},
		{"empty input", "# comment only", nil, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := commandSummary(tc.body, tc.argv); !slices.Equal(got, tc.want) {
				t.Fatalf("commandNames = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommandSummaryFilePaths(t *testing.T) {
	script := "rg -n 'go build|\\./gh-ludex' README.md ./gh-ludex 'docs/with spaces.md' README.md -g '*.pyc' https://example.com/a.go\n" +
		"cat <internal/input.go > output.txt 2>&1\n" +
		"python3 - <<'PY'\np = 'hidden.py'\nPY\n" +
		"cat <<<'ignored.md' Makefile"
	_, got := commandSummary("", []string{"/bin/zsh", "-lc", script})
	want := []string{"./gh-ludex", "Makefile", "README.md", "docs/with spaces.md", "internal/input.go", "output.txt"}
	if !slices.Equal(got, want) {
		t.Fatalf("file paths = %q, want %q", got, want)
	}
	_, got = commandSummary("", []string{"python3", "scripts/check.py", "--flag=hidden.md", "scripts/check.py"})
	if !slices.Equal(got, []string{"scripts/check.py"}) {
		t.Fatalf("argv file paths = %q, want [scripts/check.py]", got)
	}
}
