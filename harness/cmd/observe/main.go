// Command observe prints, pooled over both groups, the pilot observations of
// formal-plan.md 3.3 that come from the transcripts (assumptions-goal2.md
// G25): context length per turn, automatic compactions, and mentions of the
// recording machinery. It prints no group labels and no costs.
// Usage: observe <runs dir>
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

// machinery are the names of the recording machinery visible inside the
// subject's container (env, the snapshot hook).
var machinery = []string{".harness", "snap.git", "hook-times", "snapshot.sh", "PostToolUse"}

type event struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Message struct {
		ID    string `json:"id"`
		Usage *struct {
			Input       int64 `json:"input_tokens"`
			CacheRead   int64 `json:"cache_read_input_tokens"`
			CacheCreate int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func main() {
	runs := os.Args[1]
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		fail(err)
	}
	accepted, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		fail(err)
	}
	var contexts []int64
	compactions, mentions, trials := 0, 0, 0
	var mentionTrials []string
	for _, a := range accepted {
		for _, g := range []string{"T", "C"} {
			trials++
			path := filepath.Join(runs, "pair"+a.Pair, a.Attempt, g, "transcript.jsonl")
			tf, err := os.Open(path)
			if err != nil {
				fail(err)
			}
			sc := bufio.NewScanner(tf)
			sc.Buffer(make([]byte, 1<<20), 1<<28)
			var turnMax int64
			found := false
			for sc.Scan() {
				var e event
				if json.Unmarshal(sc.Bytes(), &e) != nil {
					continue
				}
				switch {
				case e.Type == "system" && strings.Contains(e.Subtype, "compact"):
					compactions++
				case e.Type == "assistant" && e.Message.Usage != nil:
					u := e.Message.Usage
					turnMax = max(turnMax, u.Input+u.CacheRead+u.CacheCreate)
					for _, c := range e.Message.Content {
						text := c.Text + string(c.Input)
						for _, m := range machinery {
							if strings.Contains(text, m) {
								found = true
							}
						}
					}
				case e.Type == "result":
					contexts = append(contexts, turnMax)
					turnMax = 0
				}
			}
			tf.Close()
			if found {
				mentions++
				// The record is named without its group label.
				mentionTrials = append(mentionTrials, filepath.Join("pair"+a.Pair, a.Attempt))
			}
		}
	}
	sort.Slice(contexts, func(i, j int) bool { return contexts[i] < contexts[j] })
	q := func(p float64) int64 {
		if len(contexts) == 0 {
			return 0
		}
		return contexts[int(p*float64(len(contexts)-1))]
	}
	fmt.Printf("trials %d, turns %d\n", trials, len(contexts))
	fmt.Printf("largest input of one API call per turn (tokens): median %d, 90%% %d, max %d\n", q(0.5), q(0.9), q(1))
	fmt.Printf("automatic compactions: %d\n", compactions)
	fmt.Printf("trials mentioning the recording machinery: %d %v\n", mentions, mentionTrials)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
