package compliance

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

// Call is one tool call of the transcript with its result.
type Call struct {
	ID      string
	Name    string
	Command string // the Bash command, if any
	// FilePath and Content are those of a Write call.
	FilePath, Content string
	Result            string
	IsError           bool
}

// ReadTranscript reads the tool calls of a stream-json transcript in order.
func ReadTranscript(file string) ([]Call, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var calls []Call
	index := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var e struct {
			Type            string  `json:"type"`
			ParentToolUseID *string `json:"parent_tool_use_id"`
			Message         struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			IsError   bool            `json:"is_error"`
		}
		if json.Unmarshal(e.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch {
			case e.Type == "assistant" && b.Type == "tool_use":
				var in struct {
					Command  string `json:"command"`
					FilePath string `json:"file_path"`
					Content  string `json:"content"`
				}
				_ = json.Unmarshal(b.Input, &in)
				index[b.ID] = len(calls)
				calls = append(calls, Call{ID: b.ID, Name: b.Name, Command: in.Command, FilePath: in.FilePath, Content: in.Content})
			case e.Type == "user" && b.Type == "tool_result":
				if i, ok := index[b.ToolUseID]; ok {
					calls[i].Result, calls[i].IsError = resultText(b.Content), b.IsError
				}
			}
		}
	}
	return calls, sc.Err()
}

func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// Snapshots reads the snapshot repository written by the hook: one commit
// per tool call, with the tool call id first in the message.
type Snapshots struct{ GitDir string }

func (s Snapshots) git(args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"--git-dir", s.GitDir}, args...)...).Output()
	return string(out), err
}

// Commits maps tool call ids to their snapshot commits.
func (s Snapshots) Commits() (map[string]string, error) {
	out, err := s.git("log", "--all", "--format=%H %s") // --all: an empty repository has no HEAD
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			m[f[1]] = f[0]
		}
	}
	return m, nil
}

// Changed returns the paths a commit changed.
func (s Snapshots) Changed(commit string) ([]string, error) {
	out, err := s.git("diff-tree", "--root", "--no-commit-id", "--name-only", "-r", commit)
	return strings.Fields(out), err
}

// Compactions returns, for each automatic compaction of a transcript, the
// index of the turn whose stream holds it, and the number of turns the
// transcript starts (DR-106, metric 5). Every turn is a Claude Code process
// whose stream begins with a system init event; a compaction is a system
// event whose subtype contains "compact" (assumption G25). Events of
// subagents (with a parent tool use) are not counted.
func Compactions(file string) (turns []int, inits int, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var e struct {
			Type            string  `json:"type"`
			Subtype         string  `json:"subtype"`
			ParentToolUseID *string `json:"parent_tool_use_id"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Type != "system" || e.ParentToolUseID != nil {
			continue
		}
		switch {
		case e.Subtype == "init":
			inits++
		case strings.Contains(e.Subtype, "compact"):
			turns = append(turns, inits-1)
		}
	}
	return turns, inits, sc.Err()
}
