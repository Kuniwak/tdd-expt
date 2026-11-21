package oracle

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// Client speaks the oracle protocol over a pair of streams: one JSON string
// per request line, and {"accepted": bool} or {"error": string} per response
// line.
type Client struct {
	mu sync.Mutex
	w  io.Writer
	r  *bufio.Reader
}

// NewClient returns a client that writes requests to w and reads responses from r.
func NewClient(w io.Writer, r io.Reader) *Client {
	return &Client{w: w, r: bufio.NewReader(r)}
}

type response struct {
	Accepted *bool  `json:"accepted"`
	Error    string `json:"error"`
}

// Ask sends the input and waits for the verdict.
func (c *Client) Ask(input string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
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
	if res.Error != "" {
		return false, fmt.Errorf("oracle: server error on %q: %s", input, res.Error)
	}
	if res.Accepted == nil {
		return false, fmt.Errorf("oracle: response without verdict %q", line)
	}
	return *res.Accepted, nil
}
