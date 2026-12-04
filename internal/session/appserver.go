package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Thread struct {
	ID             string       `json:"id"`
	CWD            string       `json:"cwd"`
	Path           string       `json:"path"`
	Source         threadSource `json:"source"`
	ParentThreadID string       `json:"parentThreadId"`
	CreatedAt      *int64       `json:"createdAt"`
	UpdatedAt      *int64       `json:"updatedAt"`
	GitInfo        *struct {
		SHA *string `json:"sha"`
	} `json:"gitInfo"`
	Ephemeral bool `json:"ephemeral"`
}

type threadSource string

const (
	cliSource    threadSource = "cli"
	vscodeSource threadSource = "vscode"
)

func (source threadSource) interactive() bool {
	return source == cliSource || source == vscodeSource
}

func (source *threadSource) UnmarshalJSON(data []byte) error {
	// Codex represents custom and subagent sources as objects.
	if len(data) > 0 && data[0] == '{' {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return err
		}
		*source = "unknown"
		if _, ok := fields["subAgent"]; ok {
			*source = "subAgent"
		}
		return nil
	}
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	*source = threadSource(name)
	return nil
}

type Page struct {
	Data       []Thread `json:"data"`
	NextCursor string   `json:"nextCursor"`
}

type Server struct {
	command *exec.Cmd
	input   io.WriteCloser
	output  *bufio.Scanner
	id      int
	stopIO  func() bool
}

var versionOutput = regexp.MustCompile(`^codex-cli [0-9]+\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.+-]+)?$`)

func Version(ctx context.Context, binary string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--version")
	output, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	stopIO := context.AfterFunc(ctx, func() { output.Close() })
	defer stopIO()
	data, readErr := io.ReadAll(io.LimitReader(output, 257))
	if readErr != nil || len(data) > 256 {
		cancel()
	}
	if err := cmd.Wait(); err != nil {
		return "", err
	}
	version := strings.TrimSpace(string(data))
	if readErr != nil || len(data) > 256 || !versionOutput.MatchString(version) {
		return "", errors.New("invalid Codex version output")
	}
	return version, nil
}

func Start(ctx context.Context, binary string, experimental bool) (*Server, error) {
	cmd := exec.CommandContext(ctx, binary, "app-server", "--listen", "stdio://")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	server := &Server{command: cmd, input: input, output: scanner}
	server.stopIO = context.AfterFunc(ctx, func() {
		input.Close()
		output.Close()
	})
	err = server.call("initialize", map[string]any{
		"clientInfo":   map[string]string{"name": "gh-ludex", "version": "0.1.0"},
		"capabilities": map[string]bool{"experimentalApi": experimental},
	}, nil)
	if err == nil {
		err = json.NewEncoder(input).Encode(map[string]string{"jsonrpc": "2.0", "method": "initialized"})
	}
	if err != nil {
		server.Close()
		return nil, err
	}
	return server, nil
}

func (s *Server) Close() {
	s.stopIO()
	s.input.Close()
	s.command.Process.Kill()
	s.command.Wait()
}

func (s *Server) call(method string, params any, result any) error {
	s.id++
	err := json.NewEncoder(s.input).Encode(map[string]any{
		"jsonrpc": "2.0", "id": s.id, "method": method, "params": params,
	})
	if err != nil {
		return err
	}
	for s.output.Scan() {
		var message struct {
			ID     json.RawMessage
			Result json.RawMessage
			Error  json.RawMessage
			Method string
		}
		if err := json.Unmarshal(s.output.Bytes(), &message); err != nil {
			return err
		}
		var id int
		if message.Method != "" || json.Unmarshal(message.ID, &id) != nil || id != s.id {
			continue
		}
		if (len(message.Error) != 0 && !bytes.Equal(message.Error, []byte("null"))) || len(message.Result) == 0 || string(message.Result) == "null" {
			return errors.New("Codex RPC failed")
		}
		if result != nil {
			return json.Unmarshal(message.Result, result)
		}
		return nil
	}
	if err := s.output.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func (s *Server) List(cursor string) (Page, error) {
	return s.list(cursor, map[string]any{"sourceKinds": []threadSource{cliSource, vscodeSource}})
}

// OtherSources reports source kinds seen in the checkout before the lookup ends.
func (s *Server) OtherSources(ctx context.Context, matches func(string) (bool, error)) []string {
	kinds := []string{"exec", "appServer", "subAgent", "unknown"}
	found := make(map[string]bool)
	cursors := make(map[string]bool)
	for cursor := ""; ctx.Err() == nil && !cursors[cursor]; {
		cursors[cursor] = true
		page, err := s.list(cursor, map[string]any{"sourceKinds": kinds})
		if err != nil {
			break
		}
		for _, thread := range page.Data {
			if ctx.Err() != nil {
				break
			}
			var kind string
			switch thread.Source {
			case "exec", "subAgent", "unknown":
				kind = string(thread.Source)
			case "mcp", "appServer":
				kind = "appServer"
			default:
				continue
			}
			if found[kind] {
				continue
			}
			if match, err := matches(thread.CWD); err == nil && match {
				found[kind] = true
			}
		}
		if page.NextCursor == "" || len(found) == len(kinds) {
			break
		}
		cursor = page.NextCursor
	}
	var sources []string
	for kind := range found {
		sources = append(sources, kind)
	}
	sort.Strings(sources)
	return sources
}

// Descendants requests only indexed descendants of the selected root.
func (s *Server) Descendants(ctx context.Context, rootID string) ([]Thread, error) {
	var threads []Thread
	cursors := make(map[string]bool)
	cursor := ""
	for {
		if err := ctx.Err(); err != nil {
			return threads, err
		}
		// The ancestor filter also includes scripted descendants when sourceKinds is omitted.
		page, err := s.list(cursor, map[string]any{"ancestorThreadId": rootID})
		if err != nil {
			return threads, err
		}
		threads = append(threads, page.Data...)
		cursor = page.NextCursor
		if cursor == "" {
			return threads, nil
		}
		if cursors[cursor] {
			return threads, errors.New("repeated Codex descendant cursor")
		}
		cursors[cursor] = true
	}
}

func (s *Server) list(cursor string, params map[string]any) (Page, error) {
	params["useStateDbOnly"] = true
	params["archived"] = false
	params["sortKey"] = "updated_at"
	params["sortDirection"] = "desc"
	params["limit"] = 100
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page Page
	err := s.call("thread/list", params, &page)
	if err == nil && page.Data == nil {
		err = errors.New("Codex list response is missing data")
	}
	return page, err
}
