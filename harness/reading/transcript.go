package reading

import (
	"bufio"
	"encoding/json"
	"os"
	"path"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// DefaultLimit is the number of lines a Read call without a limit reads
// (Claude Code's Read tool).
const DefaultLimit = 2000

// Call is what the measure needs from one tool call of the main agent.
type Call struct {
	Name string
	// Path is the file_path of the call inside the working directory
	// (WorkPath); empty for other paths and for calls without one.
	Path string
	// Offset and Limit are the range of a Read call (Limit is DefaultLimit
	// when the call gave none).
	Offset, Limit int
	// Failed is true when the call's result is an error.
	Failed bool
	// Compactions is the number of automatic compactions of the main agent
	// before the call in the transcript.
	Compactions int
}

// ReadCalls reads the tool calls of the main agent of a stream-json
// transcript by id. The calls of subagents (with a parent tool use) are
// left out: what a subagent reads reaches the main agent only through its
// summary. A compaction is a system event whose subtype contains "compact"
// (as compliance.Compactions, assumption G25).
func ReadCalls(file string) (map[string]Call, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	calls := map[string]Call{}
	compactions := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var e struct {
			Type            string  `json:"type"`
			Subtype         string  `json:"subtype"`
			ParentToolUseID *string `json:"parent_tool_use_id"`
			Message         struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.ParentToolUseID != nil {
			continue
		}
		if e.Type == "system" && strings.Contains(e.Subtype, "compact") {
			compactions++
			continue
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
		}
		if json.Unmarshal(e.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch {
			case e.Type == "assistant" && b.Type == "tool_use":
				var in struct {
					FilePath string `json:"file_path"`
					Offset   int    `json:"offset"`
					Limit    int    `json:"limit"`
				}
				_ = json.Unmarshal(b.Input, &in)
				if in.Limit <= 0 {
					in.Limit = DefaultLimit
				}
				calls[b.ID] = Call{Name: b.Name, Path: WorkPath(in.FilePath), Offset: in.Offset, Limit: in.Limit, Compactions: compactions}
			case e.Type == "user" && b.Type == "tool_result":
				if c, ok := calls[b.ToolUseID]; ok {
					c.Failed = b.IsError
					calls[b.ToolUseID] = c
				}
			}
		}
	}
	return calls, sc.Err()
}

// WorkPath returns a file path of a tool call relative to the working
// directory, as the snapshots name it; empty outside it. A relative path is
// taken relative to the working directory.
func WorkPath(p string) string {
	if p == "" {
		return ""
	}
	if !path.IsAbs(p) {
		p = path.Join(env.WorkDir, p)
	}
	rel, ok := strings.CutPrefix(path.Clean(p), env.WorkDir+"/")
	if !ok {
		return ""
	}
	return rel
}
