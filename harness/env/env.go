// Package env sets up and tears down the disposable containers of a trial
// (formal-plan.md 3.6): a network namespace holder with the egress
// allowlist, the npm denylist proxy in that namespace, and the agent's
// workspace, plus a network-less scoring container per scoring.
package env

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// PutFile writes content to a file in the working directory as the agent's
// user (the container's root has no capabilities to write there).
func (t *Trial) PutFile(name string, content []byte) error {
	b64 := base64.StdEncoding.EncodeToString(content)
	_, err := t.Docker("exec", t.Agent, "sh", "-c", `printf '%s' "$1" | base64 -d > "$2"`, "sh", b64, WorkDir+"/"+name)
	return err
}

// CopyOut copies a directory of the agent's container to the host directory dst.
func (t *Trial) CopyOut(src, dst string) error {
	_, err := t.Docker("cp", t.Agent+":"+src, dst)
	return err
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
