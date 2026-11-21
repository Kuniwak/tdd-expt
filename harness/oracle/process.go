// Package oracle runs the four oracle servers (formal-plan.md 1.3) as resident
// processes and asks them whether they accept inputs over JSON Lines.
package oracle

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// Ask reports whether an oracle accepts the input. An error means the oracle
// failed, which the harness classifies as a harness-side fault (formal-plan.md 3.6).
type Ask func(input string) (bool, error)

// Spec is the command that starts an oracle server.
type Spec struct {
	Name string
	Args []string
	Dir  string
}

// Process is a running oracle server.
type Process struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
}

// Start starts the oracle server.
func Start(s Spec) (*Process, error) {
	cmd := exec.Command(s.Name, s.Args...)
	cmd.Dir = s.Dir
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
	return &Process{cmd: cmd, stdin: stdin, out: bufio.NewReader(stdout)}, nil
}

type response struct {
	Accepted *bool  `json:"accepted"`
	Error    string `json:"error"`
}

// Ask sends the input and waits for the verdict.
func (p *Process) Ask(input string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	req, err := json.Marshal(input)
	if err != nil {
		return false, err
	}
	if _, err := p.stdin.Write(append(req, '\n')); err != nil {
		return false, fmt.Errorf("oracle: write: %w", err)
	}
	line, err := p.out.ReadBytes('\n')
	if err != nil {
		return false, fmt.Errorf("oracle: read: %w", err)
	}
	var res response
	if err := json.Unmarshal(line, &res); err != nil {
		return false, fmt.Errorf("oracle: malformed response %q: %w", line, err)
	}
	if res.Error != "" {
		return false, fmt.Errorf("oracle: server error on %q: %s", input, res.Error)
	}
	if res.Accepted == nil {
		return false, fmt.Errorf("oracle: response without verdict %q", line)
	}
	return *res.Accepted, nil
}

// Close stops the server by closing its input and waits for it to exit.
func (p *Process) Close() error {
	return errors.Join(p.stdin.Close(), p.cmd.Wait())
}
