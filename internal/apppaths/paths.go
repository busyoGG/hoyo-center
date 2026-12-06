// Package apppaths owns Hoyo Center's persistent storage layout.
package apppaths

import (
	"os"
	"path/filepath"
)

// Root deliberately uses the requested home path, independently of XDG state,
// config and data directories. Game files, Prefixes and the keyring stay external.
func Root() string                { home, _ := os.UserHomeDir(); return filepath.Join(home, ".cache", "hoyo_center") }
func Config() string              { return filepath.Join(Root(), "config") }
func State() string               { return filepath.Join(Root(), "state") }
func Data() string                { return filepath.Join(Root(), "data") }
func Path(parts ...string) string { return filepath.Join(append([]string{Root()}, parts...)...) }
