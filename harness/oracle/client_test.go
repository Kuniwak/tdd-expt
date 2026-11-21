package oracle_test

import (
	"bufio"
	"encoding/json"
	"io"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

// serve runs an in-memory server that answers each request with the lines
// returned by respond, and returns a client connected to it.
func serve(t *testing.T, respond func(input string) []string) *oracle.Client {
	t.Helper()
	reqR, reqW := io.Pipe()
	resR, resW := io.Pipe()
	go func() {
		s := bufio.NewScanner(reqR)
		for s.Scan() {
			var input string
			if err := json.Unmarshal(s.Bytes(), &input); err != nil {
				panic(err)
			}
			for _, line := range respond(input) {
				if _, err := io.WriteString(resW, line+"\n"); err != nil {
					return
				}
			}
		}
	}()
	t.Cleanup(func() { reqW.Close(); resW.Close() })
	return oracle.NewClient(reqW, resR)
}

func verdict(input string, accepted bool) string {
	b, err := json.Marshal(map[string]any{"input": input, "accepted": accepted})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestClient_Ask_shouldRoundTripUnusualInputs(t *testing.T) {
	// setup
	c := serve(t, func(input string) []string { return []string{verdict(input, true)} })
	inputs := []string{"a\nb", "a\rb", "a b", "a*/b", "｜（）", `"\`}

	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			// execute
			got, err := c.Ask(input)

			// assert
			if err != nil || !got {
				t.Errorf("want (true, nil), got (%v, %v)", got, err)
			}
		})
	}
}

func TestClient_Ask_shouldFailOnAMismatchedResponse(t *testing.T) {
	// setup
	c := serve(t, func(input string) []string { return []string{verdict(input+"x", true)} })

	// execute
	_, err := c.Ask("a")

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestClient_Ask_shouldStayBrokenAfterAnError(t *testing.T) {
	// setup: the first response carries an extra line, so later responses lag.
	first := true
	c := serve(t, func(input string) []string {
		if first {
			first = false
			return []string{"noise", verdict(input, true)}
		}
		return []string{verdict(input, true)}
	})
	if _, err := c.Ask("a"); err == nil {
		t.Fatal("want an error on the noisy response, got none")
	}

	// execute
	_, err := c.Ask("b")

	// assert
	if err == nil {
		t.Error("want an error after the client broke, got none")
	}
}

func TestClient_Ask_shouldRejectInvalidUTF8(t *testing.T) {
	// setup
	c := serve(t, func(input string) []string { return []string{verdict(input, true)} })

	// execute
	_, err := c.Ask("\xff")

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}
