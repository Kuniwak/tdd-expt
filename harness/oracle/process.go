// Package oracle runs the four oracle servers (formal-plan.md 1.3) as resident
// processes and asks them whether they accept inputs over JSON Lines.
package oracle

import (
	"errors"
	"io"
	"os/exec"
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
	*Client
	cmd   *exec.Cmd
	stdin io.WriteCloser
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
	return &Process{Client: NewClient(stdin, stdout), cmd: cmd, stdin: stdin}, nil
}

// Close stops the server by closing its input and waits for it to exit.
func (p *Process) Close() error {
	return errors.Join(p.stdin.Close(), p.cmd.Wait())
}
