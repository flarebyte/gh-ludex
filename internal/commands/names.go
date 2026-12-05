package commands

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

type hereDocument struct {
	delimiter string
	stripTabs bool
	python    bool
}

var pythonExecutable = regexp.MustCompile(`^python(?:[23](?:\.[0-9]+)*)?$`)
var inlineHTTPURL = regexp.MustCompile(`https?://[^\s"'\x60\\<>]+`)

// commandSummary summarizes recorded command syntax without evaluating it.
func commandSummary(script string, argv []string) (names, paths, urls []string) {
	names, paths, urls = []string{}, []string{}, []string{}
	seen := make(map[string]bool)
	seenPaths := make(map[string]bool)
	seenURLs := make(map[string]bool)
	addURL := func(word string) {
		if candidate := httpURL(word); candidate != "" && !seenURLs[candidate] {
			seenURLs[candidate] = true
			urls = append(urls, candidate)
		}
	}
	addPythonURLs := func(source string) {
		for _, candidate := range inlineHTTPURL.FindAllString(source, -1) {
			addURL(candidate)
		}
	}
	addReference := func(word string) {
		addURL(word)
		if !seenPaths[word] && looksLikeFilePath(word) {
			seenPaths[word] = true
			paths = append(paths, word)
		}
	}
	add := func(words []string) {
		name := commandName(words)
		code := pythonCodeArgument(words, name)
		for i, word := range words {
			if i == code {
				addPythonURLs(word)
			} else {
				addReference(word)
			}
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(argv) != 0 {
		body, wrapped := shellScript(argv)
		if !wrapped {
			add(argv)
			slices.Sort(paths)
			slices.Sort(urls)
			return names, paths, urls
		}
		script = body
	}
	scanCommands(script, func(words []string) {
		if body, wrapped := shellScript(words); wrapped {
			scanCommands(body, add, addReference, addPythonURLs)
		} else {
			add(words)
		}
	}, addReference, addPythonURLs)
	slices.Sort(paths)
	slices.Sort(urls)
	return names, paths, urls
}

func pythonCodeArgument(words []string, name string) int {
	if !pythonExecutable.MatchString(name) {
		return -1
	}
	i := 0
	for strings.Contains(words[i], "=") {
		i++
	}
	for i++; i+1 < len(words); i++ {
		switch words[i] {
		case "-c":
			return i + 1
		case "-", "--", "-m":
			return -1
		}
		if !strings.HasPrefix(words[i], "-") {
			break
		}
	}
	return -1
}

func httpURL(word string) string {
	if strings.HasPrefix(word, "-") {
		_, word, _ = strings.Cut(word, "=")
	}
	if !strings.HasPrefix(word, "http://") && !strings.HasPrefix(word, "https://") {
		return ""
	}
	parsed, err := url.Parse(word)
	if err != nil || parsed.Hostname() == "" || strings.ContainsAny(word, " \t\r\n") {
		return ""
	}
	return word
}

func looksLikeFilePath(word string) bool {
	if word == "" || strings.HasPrefix(word, "-") || strings.HasSuffix(word, "/") ||
		strings.Contains(word, "://") || strings.ContainsAny(word, "*?[]{}|\\$=`<>\"\n\r\t") {
		return false
	}
	base := path.Base(word)
	if base == "." || base == ".." {
		return false
	}
	if strings.ContainsRune(word, '/') {
		return true
	}
	switch base {
	case "Dockerfile", "LICENSE", "Makefile", "README":
		return true
	}
	ext := strings.TrimPrefix(path.Ext(base), ".")
	return ext != "" && !strings.ContainsFunc(ext, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	})
}

func shellScript(words []string) (string, bool) {
	if len(words) < 3 {
		return "", false
	}
	switch path.Base(words[0]) {
	case "sh", "bash", "zsh", "dash", "ksh":
	default:
		return "", false
	}
	for i, flag := range words[1 : len(words)-1] {
		if !strings.HasPrefix(flag, "-") || strings.HasPrefix(flag, "--") {
			break
		}
		if strings.ContainsRune(flag, 'c') {
			return words[i+2], true
		}
	}
	return "", false
}

func commandName(words []string) string {
	for len(words) > 0 && strings.Contains(words[0], "=") {
		words = words[1:]
	}
	if len(words) == 0 || words[0] == "" || words[0] == "!" {
		return ""
	}
	name := path.Base(words[0])
	if takesOperands(name) {
		return name
	}
	const maxCommandLevels = 4
	end := 1
	for end < min(len(words), maxCommandLevels) && looksLikeSubcommand(words[end]) {
		end++
	}
	return strings.Join(append([]string{name}, words[1:end]...), " ")
}

// These common commands primarily take operands or source code after the
// executable name. Other tools can have nested subcommands.
func takesOperands(name string) bool {
	switch name {
	case "awk", "basename", "cat", "cd", "chmod", "chown", "cmp", "cp", "curl",
		"cut", "diff", "dirname", "echo", "file", "find", "grep", "head", "jq",
		"ls", "mkdir", "mv", "node", "perl", "printf", "readlink", "realpath",
		"rg", "rm", "ruby", "sed", "sort", "stat", "tail", "tee", "touch",
		"tr", "uniq", "wc", "wget", "xargs":
		return true
	}
	return pythonExecutable.MatchString(name)
}

func looksLikeSubcommand(word string) bool {
	if word == "" || word[0] < 'a' || word[0] > 'z' || strings.HasSuffix(word, "-") {
		return false
	}
	return !strings.ContainsFunc(word, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
	})
}

// scanCommands consumes shell words and separators. Heredoc bodies are input,
// so their lines must never be interpreted as shell commands.
func scanCommands(script string, emit func([]string), redirect, pythonSource func(string)) {
	var words []string
	var pending []hereDocument
	for len(script) != 0 {
		switch script[0] {
		case ' ', '\t', '\r':
			script = script[1:]
		case '\\':
			if strings.HasPrefix(script, "\\\n") {
				script = script[2:]
				continue
			}
			fallthrough
		default:
			word, rest, complete := shellWord(script)
			if !complete {
				emit(words)
				return
			}
			words = append(words, word)
			script = rest
		case '#':
			_, rest, found := strings.Cut(script, "\n")
			script = ""
			if found {
				script = "\n" + rest
			}
		case '\n', ';', '|', '&':
			separator := script[0]
			emit(words)
			words = words[:0]
			script = script[1:]
			if separator == '\n' && len(pending) > 0 {
				script = skipHereDocuments(script, pending, pythonSource)
				pending = pending[:0]
			}
		case '<', '>':
			// A word immediately followed by a redirection can be a file
			// descriptor, but it cannot affect the executable name.
			operator := script[0]
			script = script[1:]
			heredoc := operator == '<' && strings.HasPrefix(script, "<")
			stripTabs := false
			fileRedirect := true
			if heredoc {
				script = script[1:]
				switch {
				case strings.HasPrefix(script, "<"):
					heredoc = false // Here-string.
					fileRedirect = false
					script = script[1:]
				case strings.HasPrefix(script, "-"):
					stripTabs = true
					script = script[1:]
				}
			} else if len(script) > 0 && (script[0] == operator || script[0] == '&') {
				fileRedirect = script[0] != '&'
				script = script[1:]
			}
			script = strings.TrimLeft(script, " \t")
			word, rest, complete := shellWord(script)
			if !complete || rest == script {
				emit(words)
				return
			}
			if heredoc {
				pending = append(pending, hereDocument{word, stripTabs, pythonExecutable.MatchString(commandName(words))})
			} else if fileRedirect {
				redirect(word)
			}
			script = rest
		}
	}
	emit(words)
}

func shellWord(script string) (string, string, bool) {
	var word strings.Builder
	var quote byte
	for i := 0; i < len(script); i++ {
		ch := script[i]
		if quote == 0 && strings.ContainsRune(" \t\r\n;|&<>", rune(ch)) {
			return word.String(), script[i:], true
		}
		switch {
		case ch == quote:
			quote = 0
		case quote == 0 && (ch == '\'' || ch == '"'):
			quote = ch
		case ch == '\\' && quote != '\'' && i+1 < len(script):
			next := script[i+1]
			if quote == 0 || strings.ContainsRune("\\`$\"\n", rune(next)) {
				i++
				if next != '\n' {
					word.WriteByte(next)
				}
				continue
			}
			word.WriteByte(ch)
		default:
			word.WriteByte(ch)
		}
	}
	return word.String(), "", quote == 0
}

func skipHereDocuments(script string, pending []hereDocument, pythonSource func(string)) string {
	for _, doc := range pending {
		for len(script) > 0 {
			line, rest, _ := strings.Cut(script, "\n")
			script = rest
			if doc.stripTabs {
				line = strings.TrimLeft(line, "\t")
			}
			if line == doc.delimiter {
				break
			}
			if doc.python {
				pythonSource(line)
			}
		}
	}
	return script
}
