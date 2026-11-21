package oracle

import (
	"errors"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Pinned tool locations relative to the oracle directory, created by setup.sh.
const (
	closureJar   = "vendor/closure-compiler-v20261028.jar"
	jsduckParser = "vendor/jsduck-5.3.4/type_parser.rb"
	serversDir   = "servers"
)

// Specs returns the command of each dialect's oracle server, given the absolute
// path of the oracle directory.
func Specs(dir string) [len(stage.Dialects)]Spec {
	servers := filepath.Join(dir, serversDir)
	return [len(stage.Dialects)]Spec{
		stage.JSDoc:      {Name: "node", Args: []string{"catharsis.cjs"}, Dir: servers},
		stage.Closure:    {Name: "java", Args: []string{"-cp", filepath.Join(dir, closureJar), "Closure.java"}, Dir: servers},
		stage.JSDuck:     {Name: "ruby", Args: []string{"-E", "UTF-8:UTF-8", "--disable-gems", "jsduck.rb", filepath.Join(dir, jsduckParser)}, Dir: servers},
		stage.TypeScript: {Name: "node", Args: []string{"typescript.cjs"}, Dir: servers},
	}
}

// Servers is the set of running oracle servers.
type Servers [len(stage.Dialects)]*Process

// StartAll starts the oracle server of every dialect.
func StartAll(dir string) (*Servers, error) {
	var s Servers
	for d, spec := range Specs(dir) {
		p, err := Start(spec)
		if err != nil {
			return nil, errors.Join(err, s.Close())
		}
		s[d] = p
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
