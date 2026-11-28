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
// must occur, and occur once unless every occurrence is replaced. When it
// does not occur as it is, the Edit tool also matches it with its non-ASCII
// characters written as \u escapes, as the file may write them, and writes
// the new string in the same form (seen in pilot c).
func Apply(content string, a Action) (string, error) {
	if !strings.Contains(content, a.Old) {
		if esc := escapeNonASCII(a.Old); esc != a.Old && strings.Contains(content, esc) {
			a.Old, a.New = esc, escapeNonASCII(a.New)
		}
	}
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

// WorkDir is where the fixed agent worked (env.WorkDir).
const WorkDir = "/home/dev/work"

// defaultTimeout is the Bash tool's default limit of a command.
const defaultTimeout = 2 * time.Minute

// Box is the container the changes are replayed in. Paths are relative to
// WorkDir; Run runs a command there and ignores its outcome.
type Box interface {
	Run(cmd string, timeout time.Duration, env []string)
	Read(rel string) (string, error)
	Put(rel, content string) error
}

// Replay replays the actions on the tree in box. Write and Edit whose
// result was an error are skipped, as they changed nothing; every Bash
// command runs, as a failed command may still have written files. npm
// resolves packages as of start, the time of the transcript.
func Replay(box Box, actions []Action, start time.Time) error {
	env := []string{"npm_config_before=" + start.UTC().Format(time.RFC3339)}
	for i, a := range actions {
		if a.Kind == Bash {
			timeout := a.Timeout
			if timeout == 0 {
				timeout = defaultTimeout
			}
			box.Run(a.Command, timeout, env)
			continue
		}
		if a.Failed {
			continue
		}
		rel, ok := strings.CutPrefix(a.Path, WorkDir+"/")
		if !ok {
			return fmt.Errorf("rebuild: %s outside %s", a.Path, WorkDir)
		}
		content := a.Content
		if a.Kind == Edit {
			old, err := box.Read(rel)
			if err != nil {
				return err
			}
			if content, err = Apply(old, a); err != nil {
				return fmt.Errorf("action %d of %d: %w", i+1, len(actions), err)
			}
		}
		if err := box.Put(rel, content); err != nil {
			return err
		}
	}
	return nil
}

// escapeNonASCII writes the characters outside ASCII as JavaScript \u
// escapes (surrogate pairs above the basic plane).
func escapeNonASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r <= 0xffff:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			r -= 0x10000
			fmt.Fprintf(&b, "\\u%04x\\u%04x", 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		}
	}
	return b.String()
}
