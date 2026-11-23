// Package env sets up and tears down the disposable containers of a trial
// (formal-plan.md 3.6): a network namespace holder with the egress
// allowlist, the npm denylist proxy in that namespace, and the agent's
// workspace, plus a network-less scoring container per scoring.
package env

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// Images and settings of the environment.
const (
	AgentImage    = "tdd-expt-agent:latest"
	NetguardImage = "tdd-expt-netguard:latest"
	ProxyImage    = "tdd-expt-npmproxy:latest"
	ProxyUID      = "2000"
	WorkDir       = "/home/dev/work"
	HarnessDir    = "/home/dev/.harness"
	TypeScript    = "/usr/local/lib/node_modules/typescript"
)

// FaultTmpfsEnv names the environment variable that fault injection sets to
// mount a tmpfs in the workspace container; trials never set it.
const FaultTmpfsEnv = "TDDEXPT_FAULT_AGENT_TMPFS"

// AgentEnv is the environment visible to the agent besides the image's.
var AgentEnv = []string{
	"DISABLE_AUTOUPDATER=1",
	"DISABLE_TELEMETRY=1",
	"DISABLE_ERROR_REPORTING=1",
	"ENABLE_CLAUDEAI_MCP_SERVERS=false",
	"CLAUDE_CODE_SUBAGENT_MODEL=claude-opus-5-5",
}

// Docker runs docker commands.
type Docker func(args ...string) (string, error)

// LocalDocker runs the docker CLI found on PATH, with $HOME/.docker/bin first.
func LocalDocker(args ...string) (string, error) {
	cmd := exec.Command("docker", args...)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// NewName returns a random neutral container name.
func NewName() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "tx-" + hex.EncodeToString(b)
}

// Trial is the set of containers of one trial.
type Trial struct {
	Docker Docker
	Net    string
	Proxy  string
	Agent  string
	// NetworkLog is the netguard's log of the applied rules.
	NetworkLog string
}

// Up starts the containers: the netguard with the domains, the proxy, and
// the agent's workspace with an empty working directory after git init, and
// the snapshot repository outside it.
func Up(d Docker, allowDomains, proxyDomains []string) (*Trial, error) {
	return UpImage(d, AgentImage, allowDomains, proxyDomains)
}

// UpImage is Up with another workspace image, for measurements after the
// trial that need tools the agent must not see (formal-plan.md 3.7, F5).
func UpImage(d Docker, image string, allowDomains, proxyDomains []string) (*Trial, error) {
	t := &Trial{Docker: d, Net: NewName(), Proxy: NewName(), Agent: NewName()}
	if _, err := d("run", "-d", "--name", t.Net, "--hostname", "devbox", "--cap-drop", "ALL", "--cap-add", "NET_ADMIN", "--cap-add", "NET_RAW",
		"-e", "ALLOW_DOMAINS="+strings.Join(allowDomains, " "), "-e", "PROXY_DOMAINS="+strings.Join(proxyDomains, " "), "-e", "PROXY_UID="+ProxyUID,
		NetguardImage, "allowlist"); err != nil {
		// A failed run may leave a created container behind.
		return nil, errors.Join(err, t.Down())
	}
	if err := t.waitNet(); err != nil {
		return nil, errors.Join(err, t.Down())
	}
	if _, err := d("run", "-d", "--name", t.Proxy, "--network", "container:"+t.Net, "--cap-drop", "ALL", "--security-opt", "no-new-privileges", ProxyImage); err != nil {
		return nil, errors.Join(err, t.Down())
	}
	args := []string{"run", "-d", "--name", t.Agent, "--network", "container:" + t.Net, "--user", "dev", "-w", WorkDir,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--init"}
	for _, kv := range AgentEnv {
		args = append(args, "-e", kv)
	}
	// Fault injection only (scripts/fault-inject.sh): mounts a tmpfs with
	// the given docker --tmpfs specification, e.g. one with few inodes.
	if spec := os.Getenv(FaultTmpfsEnv); spec != "" {
		args = append(args, "--tmpfs", spec)
	}
	if _, err := d(append(args, image, "sleep", "infinity")...); err != nil {
		return nil, errors.Join(err, t.Down())
	}
	setup := "git init -q " + WorkDir + " && mkdir -p " + HarnessDir + " && git init -q --bare " + HarnessDir + "/snap.git" +
		" && printf 'node_modules/\\n' > " + HarnessDir + "/snap.git/info/exclude && : > " + HarnessDir + "/hook-times.tsv"
	if _, err := d("exec", t.Agent, "sh", "-c", setup); err != nil {
		return nil, errors.Join(err, t.Down())
	}
	return t, nil
}

func (t *Trial) waitNet() error {
	for i := 0; i < 60; i++ {
		logs, _ := t.Docker("logs", t.Net)
		if strings.Contains(logs, "\nREADY\n") || strings.HasSuffix(strings.TrimSpace(logs), "READY") {
			t.NetworkLog = logs
			return nil
		}
		time.Sleep(time.Second)
	}
	logs, _ := t.Docker("logs", t.Net)
	return fmt.Errorf("env: network setup failed: %s", logs)
}

// PutFiles writes files (name to content, none for an empty map) into the
// working directory of a container as the agent's user (the container's
// root has no capabilities to write there). The files go as a tar archive
// on the standard input of one docker command, which is the same whatever
// the files are, so that the command line does not show whether a trial
// has a CLAUDE.md (DR-109, decision 2).
func PutFiles(container string, files map[string][]byte) error {
	var archive bytes.Buffer
	w := tar.NewWriter(&archive)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	now := time.Now()
	for _, name := range names {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name])), ModTime: now, Typeflag: tar.TypeReg}
		if err := w.WriteHeader(h); err != nil {
			return err
		}
		if _, err := w.Write(files[name]); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	cmd := exec.Command("docker", "exec", "-i", container, "tar", "-x", "-C", WorkDir)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var errb bytes.Buffer
	cmd.Stdin, cmd.Stderr = &archive, &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("env: put files: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	return nil
}

// CopyOut copies a directory of the agent's container to the host directory dst.
func (t *Trial) CopyOut(src, dst string) error {
	_, err := t.Docker("cp", t.Agent+":"+src, dst)
	return err
}

// Running returns an error unless the netguard, the proxy and the agent's
// containers all run. A turn that ended with an error is sent again only
// while they run; a stopped container is a harness-side fault
// (formal-plan.md 3.6, DR-114, assumption G89).
func (t *Trial) Running() error {
	out, err := t.Docker("inspect", "-f", "{{.State.Running}}", t.Net, t.Proxy, t.Agent)
	if err != nil {
		return fmt.Errorf("env: containers: %w", err)
	}
	states := strings.Fields(out)
	if len(states) != 3 {
		return fmt.Errorf("env: containers: want 3 states, got %q", out)
	}
	for i, role := range []string{"netguard", "proxy", "agent"} {
		if states[i] != "true" {
			return fmt.Errorf("env: the %s container is not running", role)
		}
	}
	return nil
}

// Down removes the containers.
func (t *Trial) Down() error {
	var errs []error
	for _, n := range []string{t.Agent, t.Proxy, t.Net} {
		if _, err := t.Docker("rm", "-f", n); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// CopyIn streams a host directory into a container as the container's user,
// so the files are writable there (docker cp would make them root's, and the
// container's root has no capabilities to change that).
func CopyIn(container, src, dst string) error {
	pack := exec.Command("tar", "-C", src, "-c", ".")
	unpack := exec.Command("docker", "exec", "-i", container, "sh", "-c", "mkdir -p "+dst+" && tar -x -C "+dst)
	unpack.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var errb bytes.Buffer
	pipe, err := pack.StdoutPipe()
	if err != nil {
		return err
	}
	unpack.Stdin, pack.Stderr, unpack.Stderr = pipe, &errb, &errb
	if err := unpack.Start(); err != nil {
		return err
	}
	if err := pack.Run(); err != nil {
		return fmt.Errorf("env: tar: %w: %s", err, errb.String())
	}
	if err := unpack.Wait(); err != nil {
		return fmt.Errorf("env: copy into container: %w: %s", err, errb.String())
	}
	return nil
}
