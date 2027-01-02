package keys

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/pins"
)

var model = pins.ImageModel{Provider: "openrouter", KeyEnv: "PLATE_TEST_KEY"}

// setup gives the test an empty config home and an unset key variable.
func setup(t *testing.T) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("PLATE_TEST_KEY", "")
	return cfg
}

// writeKeyCommand writes a config whose key_command runs script, an sh body.
func writeKeyCommand(t *testing.T, cfg, script string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "keytool")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cfg, "plate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := "key_command = [\"" + bin + "\", \"{provider}\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUnsetWithoutConfigNamesBothRoutes(t *testing.T) {
	setup(t)
	_, err := For(context.Background(), model)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"PLATE_TEST_KEY is not set", "openrouter needs an API key", "key_command", "config.toml"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestAnEmptyKeyCommandIsNone(t *testing.T) {
	cfg := setup(t)
	writeKeyCommand(t, cfg, "true")
	if err := os.WriteFile(filepath.Join(cfg, "plate", "config.toml"), []byte("key_command = []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := For(context.Background(), model); err == nil || !strings.Contains(err.Error(), "needs an API key") {
		t.Errorf("got %v", err)
	}
	if s := Source(context.Background(), model); s != "not set" {
		t.Errorf("Source = %q", s)
	}
}

func TestEnvironmentWins(t *testing.T) {
	cfg := setup(t)
	writeKeyCommand(t, cfg, "echo from-command")
	t.Setenv("PLATE_TEST_KEY", "sk-env")
	k, err := For(context.Background(), model)
	if err != nil || k != "sk-env" {
		t.Fatalf("got %q, %v", k, err)
	}
}

func TestKeyCommandGetsProviderAndIsTrimmed(t *testing.T) {
	cfg := setup(t)
	writeKeyCommand(t, cfg, `printf '  sk-%s\n' "$1"`)
	k, err := For(context.Background(), model)
	if err != nil || k != "sk-openrouter" {
		t.Fatalf("got %q, %v", k, err)
	}
}

func TestKeyCommandFailureShowsStderrNeverStdout(t *testing.T) {
	cfg := setup(t)
	writeKeyCommand(t, cfg, "echo sk-leaked; echo 'no openrouter key' >&2; exit 1")
	_, err := For(context.Background(), model)
	if err == nil {
		t.Fatal("no error")
	}
	if !strings.Contains(err.Error(), "no openrouter key") {
		t.Errorf("error %q lacks the command's stderr", err)
	}
	if strings.Contains(err.Error(), "sk-leaked") {
		t.Errorf("error %q carries stdout", err)
	}
}

func TestKeyCommandEmptyOutputFails(t *testing.T) {
	cfg := setup(t)
	writeKeyCommand(t, cfg, "true")
	if _, err := For(context.Background(), model); err == nil || !strings.Contains(err.Error(), "printed no key") {
		t.Fatalf("got %v", err)
	}
}

func TestSource(t *testing.T) {
	cfg := setup(t)
	if s := Source(context.Background(), model); s != "not set" {
		t.Errorf("no key: %q", s)
	}
	writeKeyCommand(t, cfg, "echo sk-x")
	if s := Source(context.Background(), model); s != "set by key_command" {
		t.Errorf("command: %q", s)
	}
	t.Setenv("PLATE_TEST_KEY", "sk-env")
	if s := Source(context.Background(), model); s != "set" {
		t.Errorf("env: %q", s)
	}
}
