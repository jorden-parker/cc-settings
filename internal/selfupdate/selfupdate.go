package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"strings"
)

const ModulePath = "github.com/jorden-parker/cc-settings"

const repositoryURL = "https://" + ModulePath

type Tools struct {
	LookPath func(name string) (string, error)
	Capture  func(ctx context.Context, name string, arguments ...string) (string, error)
	Stream   func(ctx context.Context, name string, arguments ...string) error
}

type Request struct {
	CurrentRevision  string
	InstallDirectory string
	SkipCompletions  bool
}

type Result struct {
	Upgraded bool
	Revision string
}

var (
	fullRevisionPattern   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pseudoRevisionPattern = regexp.MustCompile(`-([0-9a-f]{12})$`)
)

func SystemTools(output, errorOutput io.Writer) Tools {
	return Tools{
		LookPath: exec.LookPath,
		Capture: func(ctx context.Context, name string, arguments ...string) (string, error) {
			command := exec.CommandContext(ctx, name, arguments...)
			command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			captured, err := command.Output()
			return string(captured), err
		},
		Stream: func(ctx context.Context, name string, arguments ...string) error {
			command := exec.CommandContext(ctx, name, arguments...)
			command.Stdout = output
			command.Stderr = errorOutput
			return command.Run()
		},
	}
}

func remoteHeadRevision(ctx context.Context, tools Tools) string {
	if _, err := tools.LookPath("git"); err != nil {
		return ""
	}
	listing, err := tools.Capture(ctx, "git", "ls-remote", repositoryURL, "HEAD")
	if err != nil {
		return ""
	}
	fields := strings.Fields(listing)
	if len(fields) == 0 || !fullRevisionPattern.MatchString(fields[0]) {
		return ""
	}
	return fields[0]
}

func Upgrade(ctx context.Context, tools Tools, request Request) (Result, error) {
	if _, err := tools.LookPath("go"); err != nil {
		return Result{}, errors.New("upgrading builds from source and needs the Go toolchain on PATH (https://go.dev/dl/)")
	}
	latest := remoteHeadRevision(ctx, tools)
	if latest != "" && request.CurrentRevision != "" && strings.HasPrefix(latest, request.CurrentRevision) {
		return Result{Revision: latest}, nil
	}
	wantedVersion := "latest"
	if latest != "" {
		wantedVersion = latest
	}
	arguments := []string{"run", ModulePath + "@" + wantedVersion, "install"}
	if request.InstallDirectory != "" {
		arguments = append(arguments, "--dir", request.InstallDirectory)
	}
	if request.SkipCompletions {
		arguments = append(arguments, "--no-completions")
	}
	if err := tools.Stream(ctx, "go", arguments...); err != nil {
		return Result{Revision: latest}, fmt.Errorf("building %s@%s failed: %w", ModulePath, wantedVersion, err)
	}
	return Result{Upgraded: true, Revision: latest}, nil
}

func Revision(info *debug.BuildInfo) string {
	if info == nil {
		return ""
	}
	revision := ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			if setting.Value == "true" {
				return ""
			}
		}
	}
	if revision != "" {
		return revision
	}
	if match := pseudoRevisionPattern.FindStringSubmatch(info.Main.Version); match != nil {
		return match[1]
	}
	return ""
}

func RunningRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return Revision(info)
}

func ShortRevision(revision string) string {
	if len(revision) > 7 {
		return revision[:7]
	}
	return revision
}
