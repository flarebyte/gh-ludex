package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Thread struct {
	ID             string       `json:"id"`
	CWD            string       `json:"cwd"`
	Path           string       `json:"path"`
	Source         threadSource `json:"source"`
	ParentThreadID string       `json:"parentThreadId"`
	UpdatedAt      *int64       `json:"updatedAt"`
	Ephemeral      bool         `json:"ephemeral"`
}

type threadSource string

const cliSource threadSource = "cli"

func (source *threadSource) UnmarshalJSON(data []byte) error {
	// Codex represents custom and subagent sources as objects.
	if len(data) > 0 && data[0] == '{' {
		*source = ""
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

func Start(ctx context.Context, binary string) (*Server, error) {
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
		"clientInfo": map[string]string{"name": "gh-ludex", "version": "0.1.0"},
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
		if len(message.Error) != 0 || len(message.Result) == 0 || string(message.Result) == "null" {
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
	params := map[string]any{
		"useStateDbOnly": true, "archived": false, "sourceKinds": []string{"cli"},
		"sortKey": "updated_at", "sortDirection": "desc", "limit": 100,
	}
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
