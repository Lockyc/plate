// Package keys finds a provider's API key: its environment variable, else
// the output of the key_command in plate's user config
// ($XDG_CONFIG_HOME/plate/config.toml, else ~/.config/plate/config.toml).
// key_command is an argv list whose "{provider}" arguments become the
// provider's name, so one password-manager or key-store command serves every
// provider in any shell, cron job or service. A key is never part of an
// error and never written to a file.
package keys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/lockyc/plate/internal/engine"
	"github.com/lockyc/plate/internal/pins"
)

// timeout bounds key_command, which may prompt an unlocked store.
const timeout = 30 * time.Second

type config struct {
	KeyCommand []string `toml:"key_command"`
}

// For returns m's key.
func For(ctx context.Context, m pins.ImageModel) (string, error) {
	if k := os.Getenv(m.KeyEnv); k != "" {
		return k, nil
	}
	path, cmd, err := keyCommand()
	if err != nil {
		return "", err
	}
	if len(cmd) == 0 {
		return "", fmt.Errorf("%s is not set; %s needs an API key (or set key_command in %s)", m.KeyEnv, m.Provider, path)
	}
	args := make([]string, len(cmd)-1)
	for i, a := range cmd[1:] {
		args[i] = strings.ReplaceAll(a, "{provider}", m.Provider)
	}
	bin, err := exec.LookPath(cmd[0])
	if err != nil {
		return "", fmt.Errorf("%s is not set, and key_command in %s: %w", m.KeyEnv, path, err)
	}
	res, err := engine.Run(ctx, engine.Cmd{Engine: "key_command", Path: bin, Args: args, Timeout: timeout})
	if err != nil {
		return "", fmt.Errorf("%s is not set, and %w", m.KeyEnv, err)
	}
	k := string(bytes.TrimSpace(res.Stdout))
	if k == "" {
		return "", fmt.Errorf("%s is not set, and key_command in %s printed no key for %s", m.KeyEnv, path, m.Provider)
	}
	return k, nil
}

// Source says whether m has a key and where from: "set" (its variable),
// "set by key_command", or "not set". It never returns the key.
func Source(ctx context.Context, m pins.ImageModel) string {
	if os.Getenv(m.KeyEnv) != "" {
		return "set"
	}
	if _, err := For(ctx, m); err != nil {
		return "not set"
	}
	return "set by key_command"
}

// keyCommand reads key_command from the config file at path; a missing file
// or setting, or an empty list, gives an empty command.
func keyCommand() (path string, cmd []string, err error) {
	dir, err := engine.ConfigDir()
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(dir, "config.toml")
	var c config
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil, nil
		}
		return path, nil, fmt.Errorf("%s: %w", path, err)
	}
	return path, c.KeyCommand, nil
}
