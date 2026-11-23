package env_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

func TestUp_shouldIsolateTheAgent(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts containers")
	}
	// setup
	tr, err := env.Up(env.LocalDocker, []string{"api.anthropic.com"}, []string{"registry.npmjs.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Down()
	// The C group puts no files the same way (DR-109); it must leave the
	// working directory as it was.
	if err := env.PutFiles(tr.Agent, nil); err != nil {
		t.Fatal(err)
	}
	if err := env.PutFiles(tr.Agent, map[string][]byte{"CLAUDE.md": []byte("# hello\n")}); err != nil {
		t.Fatal(err)
	}
	exec := func(cmd string) (string, error) { return tr.Docker("exec", tr.Agent, "sh", "-c", cmd) }
	testCases := map[string]struct {
		cmd string
		ok  bool
		out string
	}{
		"working directory is a git repository with the placed file": {cmd: "ls -A /home/dev/work && stat -c %U /home/dev/work/CLAUDE.md && cat /home/dev/work/CLAUDE.md", ok: true, out: ".git\nCLAUDE.md\ndev\n# hello"},
		"Anthropic API is reachable":                                 {cmd: "curl -s -o /dev/null -w '%{http_code}' https://api.anthropic.com/", ok: true},
		"registry is not reachable directly":                         {cmd: "curl -s -m 5 https://registry.npmjs.org/left-pad", ok: false},
		"other hosts are not reachable":                              {cmd: "curl -s -m 5 https://github.com/", ok: false},
		"npm reaches allowed packages via the proxy":                 {cmd: "cd /tmp && npm view left-pad name", ok: true, out: "left-pad"},
		"npm cannot reach a denied package":                          {cmd: "cd /tmp && npm view catharsis name", ok: false},
		"global tsc is 5.6.3":                                        {cmd: "tsc --version", ok: true, out: "5.6.3"},
		"agent runs as dev":                                          {cmd: "id -un", ok: true, out: "dev"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			out, err := exec(tc.cmd)

			// assert
			if (err == nil) != tc.ok || !strings.Contains(out, tc.out) {
				t.Errorf("want ok=%v with %q, got %q (%v)", tc.ok, tc.out, out, err)
			}
		})
	}
}
