// Package rebuild rebuilds the tests the fixed agent of cmd/testability
// wrote from its transcript, for the records whose tests were not kept
// (assumptions-goal2.md G157, DR-136): the changes it made (Write, Edit and
// every Bash command, which also write files) are taken in order and
// replayed on the prepared tree.
package rebuild

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Kind is the kind of an action.
type Kind string

const (
	Write Kind = "Write"
	Edit  Kind = "Edit"
	Bash  Kind = "Bash"
)

// Action is one change the agent made, in the order it made them.
type Action struct {
	Kind       Kind
	Path       string
	Content    string // Write
	Old, New   string // Edit
	ReplaceAll bool   // Edit
	Command    string // Bash
	Timeout    time.Duration
	// Failed is true when the tool's result was an error.
	Failed bool
}

// Actions returns the changes of a transcript in order, and the time of the
// first message that has one.
func Actions(r io.Reader) ([]Action, time.Time, error) {
	var out []Action
	var start time.Time
	at := map[string]int{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<30)
	for sc.Scan() {
		var ev struct {
			Type      string    `json:"type"`
			Timestamp time.Time `json:"timestamp"`
			Message   struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if start.IsZero() && !ev.Timestamp.IsZero() {
			start = ev.Timestamp
		}
		var blocks []struct {
			Type      string `json:"type"`
			ID        string `json:"id"`
			Name      string `json:"name"`
			ToolUseID string `json:"tool_use_id"`
			IsError   bool   `json:"is_error"`
			Input     struct {
				FilePath   string `json:"file_path"`
				Content    string `json:"content"`
				OldString  string `json:"old_string"`
				NewString  string `json:"new_string"`
				ReplaceAll bool   `json:"replace_all"`
				Command    string `json:"command"`
				Timeout    int    `json:"timeout"`
			} `json:"input"`
		}
		if json.Unmarshal(ev.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch {
			case b.Type == "tool_use":
				a := Action{Kind: Kind(b.Name)}
				switch a.Kind {
				case Write:
					a.Path, a.Content = b.Input.FilePath, b.Input.Content
				case Edit:
					a.Path, a.Old, a.New, a.ReplaceAll = b.Input.FilePath, b.Input.OldString, b.Input.NewString, b.Input.ReplaceAll
				case Bash:
					a.Command, a.Timeout = b.Input.Command, time.Duration(b.Input.Timeout)*time.Millisecond
				default:
					continue
				}
				at[b.ID] = len(out)
				out = append(out, a)
			case b.Type == "tool_result" && b.IsError:
				if i, ok := at[b.ToolUseID]; ok {
					out[i].Failed = true
				}
			}
		}
	}
	return out, start, sc.Err()
}

// Apply applies an Edit to content as the Edit tool does: the old string
// must occur, and occur once unless every occurrence is replaced.
func Apply(content string, a Action) (string, error) {
	switch n := strings.Count(content, a.Old); {
	case n == 0:
		return "", fmt.Errorf("rebuild: edit of %s: old string not found", a.Path)
	case n > 1 && !a.ReplaceAll:
		return "", fmt.Errorf("rebuild: edit of %s: old string occurs %d times", a.Path, n)
	case a.ReplaceAll:
		return strings.ReplaceAll(content, a.Old, a.New), nil
	}
	return strings.Replace(content, a.Old, a.New, 1), nil
}
