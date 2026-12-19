package compose

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestDetectEnginePreference(t *testing.T) {
	origLookPath := lookPath
	origExec := execCommand
	t.Cleanup(func() {
		lookPath = origLookPath
		execCommand = origExec
	})

	tests := []struct {
		name       string
		engineKind string
		available  map[string]bool
		want       string
	}{
		{
			name:       "podman prefers podman compose when both installed",
			engineKind: "Podman",
			available:  map[string]bool{"docker": true, "podman": true},
			want:       "podman compose",
		},
		{
			name:       "podman falls back to podman-compose before docker compose",
			engineKind: "Podman",
			available:  map[string]bool{"docker": true, "podman-compose": true},
			want:       "podman-compose",
		},
		{
			name:       "podman falls back to docker compose when no podman provider",
			engineKind: "Podman",
			available:  map[string]bool{"docker": true},
			want:       "docker compose",
		},
		{
			name:       "docker prefers docker compose when both installed",
			engineKind: "Docker",
			available:  map[string]bool{"docker": true, "podman": true},
			want:       "docker compose",
		},
		{
			name:       "docker falls back to docker-compose before podman compose",
			engineKind: "Docker",
			available:  map[string]bool{"docker-compose": true, "podman": true},
			want:       "docker-compose",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lookPath = func(bin string) (string, error) {
				if tc.available[bin] {
					return "/usr/bin/" + bin, nil
				}
				return "", errors.New("not found")
			}
			execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				return exec.CommandContext(ctx, "true")
			}

			got, err := Detect(tc.engineKind, "unix:///run/user/1000/podman/podman.sock")
			if err != nil {
				t.Fatalf("Detect(%q) error = %v", tc.engineKind, err)
			}
			if got.Name != tc.want {
				t.Errorf("Detect(%q).Name = %q, want %q", tc.engineKind, got.Name, tc.want)
			}
			if got.socket != "unix:///run/user/1000/podman/podman.sock" {
				t.Errorf("Detect(%q).socket = %q, want socket preserved", tc.engineKind, got.socket)
			}
		})
	}
}

func TestUpRecreateSetsDockerHost(t *testing.T) {
	origExec := execCommand
	t.Cleanup(func() { execCommand = origExec })

	var captured *exec.Cmd
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "true")
		captured = cmd
		return cmd
	}

	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")

	const podmanSock = "unix:///run/user/1000/podman/podman.sock"
	p := &Provider{
		Name:   "docker compose",
		bin:    "/usr/bin/docker",
		prefix: []string{"compose"},
		socket: podmanSock,
	}
	if err := p.UpRecreate(context.Background(), "webapp", "", []string{"compose.yaml"}, "web"); err != nil {
		t.Fatalf("UpRecreate error = %v", err)
	}
	if captured == nil {
		t.Fatal("execCommand was not called")
	}
	want := "DOCKER_HOST=" + podmanSock
	if !slices.Contains(captured.Env, want) {
		t.Errorf("cmd.Env missing %q", want)
	}
	if slices.Contains(captured.Env, "DOCKER_HOST=unix:///var/run/docker.sock") {
		t.Error("cmd.Env still contains stale DOCKER_HOST")
	}
}

func TestEnvWithDockerHost(t *testing.T) {
	base := []string{"PATH=/usr/bin", "DOCKER_HOST=unix:///old.sock", "Docker_Host=unix:///other.sock", "HOME=/root"}
	got := envWithDockerHost(base, "unix:///new.sock")
	want := []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///new.sock"}
	if !slices.Equal(got, want) {
		t.Errorf("envWithDockerHost = %v, want %v", got, want)
	}
}

func TestUpRecreateCapturesCombinedOutput(t *testing.T) {
	origExec := execCommand
	t.Cleanup(func() { execCommand = origExec })

	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", "echo stdout-line; echo stderr-line >&2; exit 1")
	}

	p := &Provider{Name: "docker compose", bin: "docker", prefix: []string{"compose"}}
	err := p.UpRecreate(context.Background(), "app", "", []string{"compose.yaml"}, "web")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "stdout-line") || !strings.Contains(msg, "stderr-line") {
		t.Fatalf("error = %q, want both stdout-line and stderr-line", msg)
	}
}
