package env_test

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// fakeDocker puts on the PATH a docker that appends its arguments to
// args.log and its standard input to stdin-<n>.tar, and returns the
// directory.
func fakeDocker(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$*" >> "` + dir + `/args.log"
n=$(wc -l < "` + dir + `/args.log" | tr -d ' ')
cat > "` + dir + `/stdin-$n.tar"
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir()) // no $HOME/.docker/bin before the fake
	return dir
}

func entries(t *testing.T, path string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	r := tar.NewReader(bytes.NewReader(b))
	for {
		h, err := r.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		c, _ := io.ReadAll(r)
		if h.Mode != 0o644 || h.Typeflag != tar.TypeReg {
			t.Errorf("%s: want a regular file of mode 644, got %o, %c", h.Name, h.Mode, h.Typeflag)
		}
		out[h.Name] = string(c)
	}
}

func TestPutFiles_shouldRunTheSameCommandWhateverTheFilesAndSendThemOnTheStandardInput(t *testing.T) {
	// setup
	dir := fakeDocker(t)

	// execute: the files of the T group, then none (the C group)
	if err := env.PutFiles("tx-agent", map[string][]byte{"CLAUDE.md": []byte("# secret instruction\n")}); err != nil {
		t.Fatal(err)
	}
	if err := env.PutFiles("tx-agent", nil); err != nil {
		t.Fatal(err)
	}

	// verify: one command line for both, which names neither the file nor
	// its content; the archive carries them (DR-109, decision 2)
	b, err := os.ReadFile(filepath.Join(dir, "args.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || lines[0] != lines[1] {
		t.Fatalf("want the same command twice, got %q", lines)
	}
	if want := "exec -i tx-agent tar -x -C " + env.WorkDir; lines[0] != want {
		t.Errorf("want %q, got %q", want, lines[0])
	}
	if got := entries(t, filepath.Join(dir, "stdin-1.tar")); len(got) != 1 || got["CLAUDE.md"] != "# secret instruction\n" {
		t.Errorf("want CLAUDE.md in the first archive, got %v", got)
	}
	if got := entries(t, filepath.Join(dir, "stdin-2.tar")); len(got) != 0 {
		t.Errorf("want an empty second archive, got %v", got)
	}
}

func TestPutFiles_shouldFailWhenDockerFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\ncat > /dev/null\necho boom >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	err := env.PutFiles("tx-agent", map[string][]byte{"CLAUDE.md": []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("want the error of docker, got %v", err)
	}
}
