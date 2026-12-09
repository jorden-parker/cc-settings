package appdir

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoriesFollowXDGVariablesWhenSet(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join("/x", "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join("/x", "cache"))
	if got := Config(); got != filepath.Join("/x", "config", "cc-settings") {
		t.Fatalf("config %q", got)
	}
	if got := Cache(); got != filepath.Join("/x", "cache", "cc-settings") {
		t.Fatalf("cache %q", got)
	}
}

func TestDirectoriesDefaultToDotfoldersInHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses its own application data folders")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if got := Config(); got != filepath.Join(home, ".config", "cc-settings") {
		t.Fatalf("config %q", got)
	}
	if got := Cache(); got != filepath.Join(home, ".cache", "cc-settings") {
		t.Fatalf("cache %q", got)
	}
}
