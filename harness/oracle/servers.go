package oracle

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

//go:embed versions.env
var versionsEnv string

// versions holds the pinned tool versions shared with setup.sh.
var versions = mustParseEnv(versionsEnv)

func mustParseEnv(text string) map[string]string {
	vars := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			panic("oracle: malformed versions.env line: " + line)
		}
		vars[k] = v
	}
	for _, k := range []string{"CLOSURE_VERSION", "JSDUCK_VERSION"} {
		if vars[k] == "" {
			panic("oracle: versions.env lacks " + k)
		}
	}
	return vars
}

// Tool locations relative to the oracle directory, created by setup.sh.
var (
	closureJar   = "vendor/closure-compiler-" + versions["CLOSURE_VERSION"] + ".jar"
	jsduckParser = "vendor/jsduck-" + versions["JSDUCK_VERSION"] + "/type_parser.rb"
	// closureClasses holds Closure.class, compiled by setup.sh.
	closureClasses = "vendor/closure-classes-" + versions["CLOSURE_VERSION"]
)

const serversDir = "servers"

// Runtime is what every oracle server shares: its environment, where its
// diagnostics go, and the timeout of each answer (see Spec).
type Runtime struct {
	Env     []string
	Stderr  io.Writer
	Timeout time.Duration
}

// Specs returns the command of each dialect's oracle server, given the absolute
// path of the oracle directory.
func Specs(dir string, rt Runtime) [len(stage.Dialects)]Spec {
	servers := filepath.Join(dir, serversDir)
	spec := func(name string, args ...string) Spec {
		return Spec{Name: name, Args: args, Dir: servers, Env: rt.Env, Stderr: rt.Stderr, Timeout: rt.Timeout}
	}
	return [len(stage.Dialects)]Spec{
		stage.JSDoc: spec("node", "catharsis.cjs"),
		// The judged inputs are small: cap the heap instead of the JVM's
		// default of a quarter of physical memory.
		stage.Closure:    spec("java", "-Xmx256m", "-XX:+UseSerialGC", "-cp", filepath.Join(dir, closureJar)+":"+filepath.Join(dir, closureClasses), "Closure"),
		stage.JSDuck:     spec("ruby", "-E", "UTF-8:UTF-8", "--disable-gems", "jsduck.rb", filepath.Join(dir, jsduckParser)),
		stage.TypeScript: spec("node", "typescript.cjs"),
	}
}

// selfCheck is an input every oracle accepts (oracle-feasibility.md 4.1, stage 1).
const selfCheck = "boolean"

// Servers is the set of running oracle servers.
type Servers [len(stage.Dialects)]*Process

// StartAll starts the oracle server of every dialect and checks that each one
// accepts a known input, so that a server that fails to start is reported here.
func StartAll(dir string, rt Runtime) (*Servers, error) {
	var s Servers
	for d, spec := range Specs(dir, rt) {
		p, err := Start(spec)
		if err != nil {
			return nil, errors.Join(err, s.Close())
		}
		s[d] = p
		accepted, err := p.Ask(selfCheck)
		if err != nil || !accepted {
			return nil, errors.Join(fmt.Errorf("oracle: self-check of dialect %d failed (accepted=%v)", d, accepted), err, s.Close())
		}
	}
	return &s, nil
}

// Asks returns the Ask of each server.
func (s *Servers) Asks() Asks {
	var a Asks
	for d, p := range s {
		a[d] = p.Ask
	}
	return a
}

// Close stops every started server.
func (s *Servers) Close() error {
	var errs []error
	for _, p := range s {
		if p != nil {
			errs = append(errs, p.Close())
		}
	}
	return errors.Join(errs...)
}
