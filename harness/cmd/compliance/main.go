package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func main() {
	calls, err := compliance.ReadTranscript(os.Args[1] + "/transcript.jsonl")
	if err != nil {
		panic(err)
	}
	ev, err := compliance.Extract(calls, compliance.Snapshots{GitDir: os.Args[1] + "/harness/snap.git"})
	if err != nil {
		panic(err)
	}
	kinds := map[compliance.Kind]int{}
	for _, e := range ev {
		kinds[e.Kind]++
	}
	fmt.Println("calls", len(calls), "events by kind (body,test,run):", kinds[compliance.BodyChange], kinds[compliance.TestChange], kinds[compliance.Run])
}
