// Package oracle runs the four oracle servers (formal-plan.md 1.3) as resident
// processes and asks them whether they accept inputs over JSON Lines
// (PROTOCOL.md).
package oracle

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// Ask reports whether an oracle accepts the input. An error means the oracle
// failed, which the harness classifies as a harness-side fault (formal-plan.md 3.6).
type Ask func(input string) (bool, error)

// Spec is the command that starts an oracle server. Every field is required:
// Env is the complete environment of the server (pass an empty slice for
// none), Stderr receives its diagnostics (pass io.Discard to drop them), and
// Timeout bounds each answer and the shutdown.
type Spec struct {
	Name    string
	Args    []string
	Dir     string
	Env     []string
	Stderr  io.Writer
	Timeout time.Duration
}

// Process is a running oracle server.
type Process struct {
	client  *Client
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	timeout time.Duration
	exited  chan error
}

// Start starts the oracle server.
func Start(s Spec) (*Process, error) {
	switch {
	case s.Env == nil:
		return nil, errors.New("oracle: Spec.Env is required")
	case s.Stderr == nil:
		return nil, errors.New("oracle: Spec.Stderr is required")
	case s.Timeout <= 0:
		return nil, errors.New("oracle: Spec.Timeout must be positive")
	}
	cmd := exec.Command(s.Name, s.Args...)
	cmd.Dir = s.Dir
	cmd.Env = s.Env
	cmd.Stderr = s.Stderr
	// A process group lets kill reach the server's children, which may hold the pipes.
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
	p := &Process{client: NewClient(stdin, stdout), cmd: cmd, stdin: stdin, stdout: stdout, timeout: s.Timeout, exited: make(chan error, 1)}
	go func() { p.exited <- cmd.Wait() }()
	return p, nil
}

// Ask asks the server about the input. If the server does not answer within
// the timeout, it is killed and the process stays broken.
func (p *Process) Ask(input string) (bool, error) {
	timer := time.AfterFunc(p.timeout, p.kill)
	defer timer.Stop()
	accepted, err := p.client.Ask(input)
	if err != nil && !timer.Stop() {
		return false, fmt.Errorf("oracle: no answer within %v: %w", p.timeout, err)
	}
	return accepted, err
}

// Close closes the server's input and waits for it to exit, killing it if it
// does not exit within the timeout.
func (p *Process) Close() error {
	closeErr := p.stdin.Close()
	select {
	case err := <-p.exited:
		return errors.Join(closeErr, err)
	case <-time.After(p.timeout):
		p.kill()
		return errors.Join(closeErr, fmt.Errorf("oracle: server did not exit within %v", p.timeout), <-p.exited)
	}
}

// kill kills the server's process group and closes its output so that a
// pending read returns.
func (p *Process) kill() {
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	_ = p.stdout.Close()
}
