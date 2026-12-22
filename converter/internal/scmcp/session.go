// Package scmcp talks to SolidCraft's headless MCP session (`solidcraft-cli mcp --headless`) over JSON-RPC on stdio.
package scmcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"
)

var (
	ErrSessionEnded = errors.New("the SolidCraft session ended")
	ErrTimeout      = errors.New("the SolidCraft session did not answer in time")
)

const stderrCap = 8 << 10

type Config struct {
	CLI            string
	WorkDir        string
	CommandTimeout time.Duration
	AllowAnyPath   bool
	Logger         *slog.Logger
	Tap            io.Writer
}

// ToolError is a tool call that the session answered with isError.
type ToolError struct {
	Tool string
	Text string
}

func (e *ToolError) Error() string { return fmt.Sprintf("%s: %s", e.Tool, e.Text) }

type response struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type toolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

// Session is one open SolidCraft design. It serves one request at a time.
type Session struct {
	cfg     Config
	log     *slog.Logger
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	replies chan response
	stderr  *capped
	started time.Time

	mu     sync.Mutex
	nextID int
	closed bool
	exit   chan struct{}
}

// Start launches the session and completes the MCP handshake.
func Start(ctx context.Context, cfg Config) (*Session, error) {
	if cfg.CommandTimeout <= 0 {
		cfg.CommandTimeout = 120 * time.Second
	}
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	args := []string{"mcp", "--headless"}
	if cfg.AllowAnyPath {
		args = append(args, "--allow-any-path")
	}
	cmd := exec.Command(cfg.CLI, args...)
	cmd.Dir = cfg.WorkDir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("session stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("session stdout: %w", err)
	}
	s := &Session{cfg: cfg, log: log, cmd: cmd, stdin: stdin, replies: make(chan response, 16),
		stderr: &capped{limit: stderrCap}, started: time.Now(), exit: make(chan struct{})}
	cmd.Stderr = s.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", cfg.CLI, err)
	}
	go s.read(stdout)
	if _, err := s.request(ctx, "initialize", map[string]any{"protocolVersion": "2024-11-05",
		"capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "fusion2sc", "version": "1"}}); err != nil {
		s.kill()
		return nil, fmt.Errorf("session handshake: %w", err)
	}
	if err := s.notify("notifications/initialized"); err != nil {
		s.kill()
		return nil, err
	}
	log.Info("session.start", "pid", cmd.Process.Pid, "cli", cfg.CLI)
	return s, nil
}

func (s *Session) read(stdout io.Reader) {
	defer close(s.exit)
	defer close(s.replies)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 1<<20), 256<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var r response
		if err := json.Unmarshal(line, &r); err != nil || r.ID == 0 {
			continue
		}
		s.replies <- r
	}
}

func (s *Session) notify(method string) error {
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	_, err = s.stdin.Write(append(line, '\n'))
	return err
}

func (s *Session) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := s.nextID
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, fmt.Errorf("encode %s request: %w", method, err)
	}
	if _, err := s.stdin.Write(append(line, '\n')); err != nil {
		return nil, fmt.Errorf("%w: write failed: %v; stderr: %s", ErrSessionEnded, err, s.stderr.String())
	}
	timer := time.NewTimer(s.cfg.CommandTimeout)
	defer timer.Stop()
	for {
		select {
		case r, ok := <-s.replies:
			if !ok {
				return nil, fmt.Errorf("%w; stderr: %s", ErrSessionEnded, s.stderr.String())
			}
			if r.ID != id {
				continue
			}
			return s.finish(method, params, r)
		case <-timer.C:
			s.kill()
			return nil, fmt.Errorf("%w: %s after %s", ErrTimeout, method, s.cfg.CommandTimeout)
		case <-ctx.Done():
			s.kill()
			return nil, ctx.Err()
		}
	}
}

func (s *Session) finish(method string, params any, r response) (json.RawMessage, error) {
	if s.cfg.Tap != nil {
		record, err := json.Marshal(map[string]any{"method": method, "params": params, "reply": r})
		if err == nil {
			_, _ = s.cfg.Tap.Write(append(record, '\n'))
		}
	}
	if r.Error != nil {
		return nil, fmt.Errorf("%s: %s", method, r.Error.Message)
	}
	return r.Result, nil
}

// Tool calls one MCP tool and returns its JSON text. A refusal comes back as *ToolError.
func (s *Session) Tool(ctx context.Context, name string, args any) (json.RawMessage, error) {
	raw, err := s.request(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	var res toolResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("decode %s result: %w", name, err)
	}
	var text bytes.Buffer
	for _, c := range res.Content {
		text.WriteString(c.Text)
	}
	if res.IsError {
		return nil, &ToolError{Tool: name, Text: text.String()}
	}
	return json.RawMessage(text.Bytes()), nil
}

func (s *Session) kill() {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// Close ends the session.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	_ = s.stdin.Close()
	s.kill()
	<-s.exit
	err := s.cmd.Wait()
	s.log.Info("session.end", "duration_ms", time.Since(s.started).Milliseconds(), "stderr_bytes", s.stderr.total)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return err
	}
	return nil
}

type capped struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
	total int
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total += len(p)
	if room := c.limit - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (c *capped) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}
