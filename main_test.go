package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestUpStepsPullThenUp(t *testing.T) {
	got := upSteps([]string{"compose.yml"}, []string{"compose.yml", "override.json"}, []string{"--detach"})
	want := [][]string{
		{"compose", "-f", "compose.yml", "pull", "--quiet"},
		{"compose", "-f", "compose.yml", "-f", "override.json", "up", "--detach"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestSetImageTagUsesTheCheckedOutCommit(t *testing.T) {
	dir := newProject(t)
	t.Setenv("IMAGE_TAG", "")
	os.Unsetenv("IMAGE_TAG")
	head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := setImageTag(dir); err != nil {
		t.Fatal(err)
	}
	if got, want := os.Getenv("IMAGE_TAG"), strings.TrimSpace(string(head)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSetImageTagKeepsTheEnvironment(t *testing.T) {
	t.Setenv("IMAGE_TAG", "dev")
	if err := setImageTag(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("IMAGE_TAG"); got != "dev" {
		t.Errorf("got %q", got)
	}
}

func TestCheckEnvFileAllowsOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkEnvFile(dir); err != nil {
		t.Error(err)
	}
}

func TestCheckEnvFileRefusesOthers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkEnvFile(dir); err == nil {
		t.Error("got no error")
	}
}

func TestCheckEnvFileAllowsMissing(t *testing.T) {
	if err := checkEnvFile(t.TempDir()); err != nil {
		t.Error(err)
	}
}
