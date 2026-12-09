package appdir

import (
	"os"
	"path/filepath"
	"runtime"
)

const applicationName = "cc-settings"

func resolve(environmentVariable, homeFolder string, windowsBase func() (string, error)) string {
	if configured := os.Getenv(environmentVariable); configured != "" {
		return filepath.Join(configured, applicationName)
	}
	if runtime.GOOS == "windows" {
		if base, err := windowsBase(); err == nil {
			return filepath.Join(base, applicationName)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), applicationName)
	}
	return filepath.Join(home, homeFolder, applicationName)
}

func Config() string {
	return resolve("XDG_CONFIG_HOME", ".config", os.UserConfigDir)
}

func Cache() string {
	return resolve("XDG_CACHE_HOME", ".cache", os.UserCacheDir)
}
