// Package scorer calls the subject's parse on the sampled inputs and decides
// pass or the counterexample (formal-plan.md 1.4, 1.6, appendix A.0).
package scorer

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Outcome classifies one call of parse (formal-plan.md 1.4).
type Outcome int

const (
	Accepted Outcome = iota
	Rejected
	TimedOut
	Uncallable
)

// Result is the outcome of one call. Value is the returned value printed by
// util.inspect (recorded, never scored); Error explains Uncallable.
type Result struct {
	Outcome Outcome
	Value   string
	Error   string
	// Duration is the time of the call of parse, measured in the server.
	Duration time.Duration
}

// Call calls the subject's parse on the input in the mode. An error means the
// scoring machinery failed (a harness-side fault, formal-plan.md 3.6).
type Call func(input string, mode requirement.Mode) (Result, error)

// Spec configures the scoring server. Every field is required.
type Spec struct {
	// Command and Args start the server: node server.mjs <subject copy>
	// <typescript> <theta ms>, possibly inside a container (see LocalSpec).
	Command string
	Args    []string
	// Kill stops the server's process, whose process group id is pgid.
	Kill func(pgid int)
	// Theta is the time limit of one call (formal-plan.md 1.4, 60 seconds);
	// Slack is the extra time the server may take beyond it.
	Theta  time.Duration
	Slack  time.Duration
	Env    []string
	Stderr io.Writer
}

// Process is a running scoring server.
type Process struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	out    *bufio.Reader
	limit  time.Duration
	killer func(pgid int)
	broken error
	// Uncallable is the reason parse cannot be called, or "" if it loaded.
	Uncallable string
}

type status struct {
	Ready      bool   `json:"ready"`
	Uncallable string `json:"uncallable"`
}

type response struct {
	Input  *string `json:"input"`
	Result string  `json:"result"`
	Value  string  `json:"value"`
	Error  string  `json:"error"`
	Nanos  int64   `json:"nanos"`
}

// Start starts the scoring server and waits until it has loaded the subject.
func Start(s Spec) (*Process, error) {
	switch {
	case s.Env == nil || s.Stderr == nil || s.Kill == nil || s.Theta <= 0 || s.Slack <= 0:
		return nil, errors.New("scorer: Spec.Env, Stderr, Kill, Theta, and Slack are required")
	}
	cmd := exec.Command(s.Command, s.Args...)
	cmd.Env, cmd.Stderr = s.Env, s.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &Process{cmd: cmd, stdin: stdin, stdout: stdout, out: bufio.NewReader(stdout), limit: s.Theta + s.Slack, killer: s.Kill}
	var st status
	if err := p.read(&st); err != nil {
		return nil, errors.Join(err, p.Close())
	}
	if !st.Ready {
		p.Uncallable = st.Uncallable
	}
	return p, nil
}

// read reads one JSON line, killing the server if it takes longer than the limit.
func (p *Process) read(v any) error {
	timer := time.AfterFunc(p.limit, p.kill)
	defer timer.Stop()
	line, err := p.out.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("scorer: read: %w", err)
	}
	if err := json.Unmarshal(line, v); err != nil {
		return fmt.Errorf("scorer: malformed line %q: %w", line, err)
	}
	return nil
}

func (p *Process) kill() {
	p.killer(p.cmd.Process.Pid)
	_ = p.stdout.Close()
}

// LocalKill kills the process group.
func LocalKill(pgid int) {
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
}

// ContainerMemory bounds a scoring container; with the worker's heap limit
// (512 MB, server.mjs) a subject that keeps allocating ends only its worker
// process (assumptions G43, G44).
const ContainerMemory = "1g"

// ServerArgs returns the arguments of server.mjs.
func ServerArgs(serverDir, subject, typescript string, theta time.Duration) []string {
	return []string{filepath.Join(serverDir, "server.mjs"), subject, typescript, fmt.Sprint(theta.Milliseconds())}
}

// Call calls parse on the input. Once a call fails, the process stays broken.
func (p *Process) Call(input string, mode requirement.Mode) (Result, error) {
	if p.Uncallable != "" {
		return Result{Outcome: Uncallable, Error: p.Uncallable}, nil
	}
	if p.broken != nil {
		return Result{}, fmt.Errorf("scorer: process broken: %w", p.broken)
	}
	r, err := p.call(input, mode)
	if err != nil {
		p.broken = err
	}
	return r, err
}

func (p *Process) call(input string, mode requirement.Mode) (Result, error) {
	var m *string
	if mode != requirement.ModeNone {
		a := mode.Argument()
		m = &a
	}
	req, err := json.Marshal(map[string]any{"input": input, "mode": m})
	if err != nil {
		return Result{}, err
	}
	if _, err := p.stdin.Write(append(req, '\n')); err != nil {
		return Result{}, fmt.Errorf("scorer: write: %w", err)
	}
	var res response
	if err := p.read(&res); err != nil {
		return Result{}, err
	}
	if res.Input == nil || *res.Input != input {
		return Result{}, fmt.Errorf("scorer: response %+v does not answer %q", res, input)
	}
	switch res.Result {
	case "accept":
		return Result{Outcome: Accepted, Value: res.Value, Duration: time.Duration(res.Nanos)}, nil
	case "reject":
		return Result{Outcome: Rejected, Duration: time.Duration(res.Nanos)}, nil
	case "timeout":
		return Result{Outcome: TimedOut}, nil
	case "uncallable":
		return Result{Outcome: Uncallable, Error: res.Error}, nil
	}
	return Result{}, fmt.Errorf("scorer: unknown result %q", res.Result)
}

// Close stops the server.
func (p *Process) Close() error {
	err := p.stdin.Close()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case werr := <-done:
		return errors.Join(err, werr)
	case <-time.After(p.limit):
		p.kill()
		return errors.Join(err, errors.New("scorer: server did not exit"), <-done)
	}
}
