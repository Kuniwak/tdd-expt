package oracle

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"unicode/utf8"
)

// Client speaks the oracle protocol over a pair of streams: one JSON string
// per request line, and {"input": string, "accepted": bool} or
// {"input": string, "error": string} per response line. The response echoes
// the input so that a lagging stream is detected.
//
// After any error the client is broken: the streams may be out of step, so
// every later Ask fails with the first error.
type Client struct {
	mu     sync.Mutex
	w      io.Writer
	r      *bufio.Reader
	broken error
}

// NewClient returns a client that writes requests to w and reads responses from r.
func NewClient(w io.Writer, r io.Reader) *Client {
	return &Client{w: w, r: bufio.NewReader(r)}
}

type response struct {
	Input    *string `json:"input"`
	Accepted *bool   `json:"accepted"`
	Error    string  `json:"error"`
}

// Ask sends the input and waits for the verdict.
func (c *Client) Ask(input string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken != nil {
		return false, fmt.Errorf("oracle: client broken: %w", c.broken)
	}
	accepted, err := c.ask(input)
	if err != nil {
		c.broken = err
	}
	return accepted, err
}

func (c *Client) ask(input string) (bool, error) {
	if !utf8.ValidString(input) {
		// JSON would silently replace the invalid bytes with U+FFFD.
		return false, fmt.Errorf("oracle: input %q is not valid UTF-8", input)
	}
	req, err := json.Marshal(input)
	if err != nil {
		return false, err
	}
	if _, err := c.w.Write(append(req, '\n')); err != nil {
		return false, fmt.Errorf("oracle: write: %w", err)
	}
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		return false, fmt.Errorf("oracle: read: %w", err)
	}
	var res response
	if err := json.Unmarshal(line, &res); err != nil {
		return false, fmt.Errorf("oracle: malformed response %q: %w", line, err)
	}
	if res.Input == nil || *res.Input != input {
		return false, fmt.Errorf("oracle: response %q does not answer %q", line, input)
	}
	if res.Error != "" {
		return false, fmt.Errorf("oracle: server error on %q: %s", input, res.Error)
	}
	if res.Accepted == nil {
		return false, fmt.Errorf("oracle: response without verdict %q", line)
	}
	return *res.Accepted, nil
}
