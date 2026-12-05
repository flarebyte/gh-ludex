package commands

import (
	"path"
	"strings"
)

type hereDocument struct {
	delimiter string
	stripTabs bool
}

// commandNames summarizes recorded command syntax without evaluating it.
func commandNames(script string, argv []string) []string {
	names := []string{}
	seen := make(map[string]bool)
	add := func(words []string) {
		name := commandName(words)
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(argv) != 0 {
		body, wrapped := shellScript(argv)
		if !wrapped {
			add(argv)
			return names
		}
		script = body
	}
	scanCommands(script, func(words []string) {
		if body, wrapped := shellScript(words); wrapped {
			scanCommands(body, add)
		} else {
			add(words)
		}
	})
	return names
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
	switch name {
	case "git", "go", "gh", "docker", "npm", "kubectl", "cargo":
		if len(words) > 1 && looksLikeSubcommand(words[1]) {
			return name + " " + words[1]
		}
	}
	return name
}

func looksLikeSubcommand(word string) bool {
	if word == "" || word[0] < 'a' || word[0] > 'z' {
		return false
	}
	return !strings.ContainsFunc(word, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
	})
}

// scanCommands consumes shell words and separators. Heredoc bodies are input,
// so their lines must never be interpreted as shell commands.
func scanCommands(script string, emit func([]string)) {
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
				script = skipHereDocuments(script, pending)
				pending = pending[:0]
			}
		case '<', '>':
			// A word immediately followed by a redirection can be a file
			// descriptor, but it cannot affect the executable name.
			operator := script[0]
			script = script[1:]
			heredoc := operator == '<' && strings.HasPrefix(script, "<")
			stripTabs := false
			if heredoc {
				script = script[1:]
				switch {
				case strings.HasPrefix(script, "<"):
					heredoc = false // Here-string.
					script = script[1:]
				case strings.HasPrefix(script, "-"):
					stripTabs = true
					script = script[1:]
				}
			} else if len(script) > 0 && (script[0] == operator || script[0] == '&') {
				script = script[1:]
			}
			script = strings.TrimLeft(script, " \t")
			word, rest, complete := shellWord(script)
			if !complete || rest == script {
				emit(words)
				return
			}
			if heredoc {
				pending = append(pending, hereDocument{word, stripTabs})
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

func skipHereDocuments(script string, pending []hereDocument) string {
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
		}
	}
	return script
}
