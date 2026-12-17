// Package compose detects and invokes the available compose provider
// (docker compose, podman compose, docker-compose, podman-compose).
package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Provider is a detected, working compose provider.
type Provider struct {
	Name   string   // human-readable, e.g. "podman compose"
	bin    string   // executable path
	prefix []string // e.g. ["compose"] for docker/podman, [] for *-compose
	socket string   // connected engine socket, passed as DOCKER_HOST
}

// candidate pairs an executable with the args that invoke compose.
type candidate struct {
	name   string
	bin    string
	prefix []string
}

var (
	dockerCompose  = candidate{"docker compose", "docker", []string{"compose"}}
	podmanCompose  = candidate{"podman compose", "podman", []string{"compose"}}
	dockerCompose1 = candidate{"docker-compose", "docker-compose", nil}
	podmanCompose1 = candidate{"podman-compose", "podman-compose", nil}
)

func candidatesFor(engineKind string) []candidate {
	if strings.EqualFold(engineKind, "podman") {
		return []candidate{podmanCompose, podmanCompose1, dockerCompose, dockerCompose1}
	}
	return []candidate{dockerCompose, dockerCompose1, podmanCompose, podmanCompose1}
}

// execCommand is replaceable in tests.
var execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...) // #nosec G204 -- name is a provider binary from a fixed candidate list, resolved via LookPath
}

var lookPath = exec.LookPath

// Detect returns the first provider whose `version` probe succeeds, preferring
// providers that match engineKind ("Podman" or "Docker"). When socket is
// non-empty, UpRecreate sets DOCKER_HOST to it so the provider targets the
// connected engine.
func Detect(engineKind, socket string) (*Provider, error) {
	for _, cand := range candidatesFor(engineKind) {
		path, err := lookPath(cand.bin)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		args := append(append([]string{}, cand.prefix...), "version")
		err = execCommand(ctx, path, args...).Run()
		cancel()
		if err == nil {
			return &Provider{Name: cand.name, bin: path, prefix: cand.prefix, socket: socket}, nil
		}
	}
	return nil, errors.New("no compose provider found (looked for: docker compose, podman compose, docker-compose, podman-compose)")
}

// envWithDockerHost returns a copy of base with DOCKER_HOST set to socket,
// replacing any existing DOCKER_HOST entry.
func envWithDockerHost(base []string, socket string) []string {
	const prefix = "DOCKER_HOST="
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if len(kv) >= len(prefix) && strings.EqualFold(kv[:len(prefix)], prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+socket)
}

// UpRecreate recreates a compose service: up -d --force-recreate <service>.
// Project metadata comes from the container's compose labels. The project
// directory is applied as the command's working directory (the common
// denominator across all four providers; --project-directory is not
// supported by podman-compose). Stderr is captured for the failure state.
func (p *Provider) UpRecreate(ctx context.Context, project, dir string, configFiles []string, service string) error {
	args := append([]string{}, p.prefix...)
	args = append(args, "-p", project)
	for _, f := range configFiles {
		args = append(args, "-f", f)
	}
	args = append(args, "up", "-d", "--force-recreate", service)

	cmd := execCommand(ctx, p.bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if p.socket != "" {
		cmd.Env = envWithDockerHost(os.Environ(), p.socket)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s up failed: %s", p.Name, msg)
	}
	return nil
}

// SplitConfigFiles splits the com.docker.compose.project.config_files label
// value into individual file paths.
func SplitConfigFiles(label string) []string {
	var out []string
	for _, f := range strings.Split(label, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}
