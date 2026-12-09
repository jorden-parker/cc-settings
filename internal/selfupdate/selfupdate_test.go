package selfupdate

import (
	"context"
	"errors"
	"runtime/debug"
	"strings"
	"testing"
)

const latestRevision = "0123456789abcdef0123456789abcdef01234567"

type recordedTools struct {
	missing      map[string]bool
	remoteOutput string
	remoteError  error
	installError error
	captured     [][]string
	streamed     [][]string
}

func (r *recordedTools) tools() Tools {
	return Tools{
		LookPath: func(name string) (string, error) {
			if r.missing[name] {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + name, nil
		},
		Capture: func(_ context.Context, name string, arguments ...string) (string, error) {
			r.captured = append(r.captured, append([]string{name}, arguments...))
			return r.remoteOutput, r.remoteError
		},
		Stream: func(_ context.Context, name string, arguments ...string) error {
			r.streamed = append(r.streamed, append([]string{name}, arguments...))
			return r.installError
		},
	}
}

func TestUpgradeDoesNothingWhenTheRunningBuildIsTheLatestCommit(t *testing.T) {
	recorded := &recordedTools{remoteOutput: latestRevision + "\tHEAD\n"}
	result, err := Upgrade(context.Background(), recorded.tools(), Request{CurrentRevision: latestRevision[:12]})
	if err != nil || result.Upgraded || result.Revision != latestRevision {
		t.Fatalf("result %+v err %v", result, err)
	}
	if len(recorded.streamed) != 0 {
		t.Fatalf("nothing should be rebuilt, ran %v", recorded.streamed)
	}
	if got := strings.Join(recorded.captured[0], " "); got != "git ls-remote https://github.com/jorden-parker/cc-settings HEAD" {
		t.Fatalf("looked up the latest commit with %q", got)
	}
}

func TestUpgradeRebuildsTheLatestCommitOverTheInstalledCopy(t *testing.T) {
	recorded := &recordedTools{remoteOutput: latestRevision + "\tHEAD\n"}
	result, err := Upgrade(context.Background(), recorded.tools(), Request{CurrentRevision: "ffffffffffff", InstallDirectory: "/home/me/.local/bin"})
	if err != nil || !result.Upgraded || result.Revision != latestRevision {
		t.Fatalf("result %+v err %v", result, err)
	}
	wanted := "go run github.com/jorden-parker/cc-settings@" + latestRevision + " install --dir /home/me/.local/bin"
	if len(recorded.streamed) != 1 || strings.Join(recorded.streamed[0], " ") != wanted {
		t.Fatalf("ran %v, wanted %q", recorded.streamed, wanted)
	}
}

func TestUpgradeRebuildsWhenTheRunningRevisionIsUnknown(t *testing.T) {
	recorded := &recordedTools{remoteOutput: latestRevision + "\tHEAD\n"}
	result, err := Upgrade(context.Background(), recorded.tools(), Request{SkipCompletions: true})
	if err != nil || !result.Upgraded {
		t.Fatalf("result %+v err %v", result, err)
	}
	wanted := "go run github.com/jorden-parker/cc-settings@" + latestRevision + " install --no-completions"
	if strings.Join(recorded.streamed[0], " ") != wanted {
		t.Fatalf("ran %v, wanted %q", recorded.streamed, wanted)
	}
}

func TestUpgradeFallsBackToLatestWhenTheCommitCannotBeLookedUp(t *testing.T) {
	for name, recorded := range map[string]*recordedTools{
		"git is missing":       {missing: map[string]bool{"git": true}},
		"the lookup fails":     {remoteError: errors.New("offline")},
		"the reply is unclear": {remoteOutput: "warning: something else\n"},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := Upgrade(context.Background(), recorded.tools(), Request{CurrentRevision: latestRevision})
			if err != nil || !result.Upgraded || result.Revision != "" {
				t.Fatalf("result %+v err %v", result, err)
			}
			if got := strings.Join(recorded.streamed[0], " "); got != "go run github.com/jorden-parker/cc-settings@latest install" {
				t.Fatalf("ran %q", got)
			}
		})
	}
}

func TestUpgradeExplainsThatItNeedsGo(t *testing.T) {
	recorded := &recordedTools{missing: map[string]bool{"go": true}}
	_, err := Upgrade(context.Background(), recorded.tools(), Request{})
	if err == nil || !strings.Contains(err.Error(), "Go toolchain") {
		t.Fatalf("got %v", err)
	}
	if len(recorded.captured)+len(recorded.streamed) != 0 {
		t.Fatal("nothing should run without Go")
	}
}

func TestUpgradeReportsAFailedBuild(t *testing.T) {
	recorded := &recordedTools{remoteOutput: latestRevision + "\tHEAD\n", installError: errors.New("exit status 1")}
	result, err := Upgrade(context.Background(), recorded.tools(), Request{})
	if err == nil || result.Upgraded {
		t.Fatalf("result %+v err %v", result, err)
	}
}

func buildInfo(version string, settings map[string]string) *debug.BuildInfo {
	info := &debug.BuildInfo{Main: debug.Module{Path: ModulePath, Version: version}}
	for key, value := range settings {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: key, Value: value})
	}
	return info
}

func TestRevisionComesFromTheBuildInformation(t *testing.T) {
	cases := []struct {
		name   string
		info   *debug.BuildInfo
		wanted string
	}{
		{"installed from the module proxy", buildInfo("v0.0.0-20261209101112-0123456789ab", nil), "0123456789ab"},
		{"built in a clean checkout", buildInfo("(devel)", map[string]string{"vcs.revision": latestRevision, "vcs.modified": "false"}), latestRevision},
		{"built in a modified checkout", buildInfo("(devel)", map[string]string{"vcs.revision": latestRevision, "vcs.modified": "true"}), ""},
		{"a modified pseudo-version", buildInfo("v0.0.0-20261209101112-0123456789ab+dirty", nil), ""},
		{"a tagged release", buildInfo("v1.2.3", nil), ""},
		{"go run in a checkout", buildInfo("(devel)", nil), ""},
		{"no build information", nil, ""},
	}
	for _, testCase := range cases {
		if got := Revision(testCase.info); got != testCase.wanted {
			t.Errorf("%s: got %q, wanted %q", testCase.name, got, testCase.wanted)
		}
	}
}

func TestShortRevision(t *testing.T) {
	if got := ShortRevision(latestRevision); got != "0123456" {
		t.Fatalf("got %q", got)
	}
	if got := ShortRevision("abc"); got != "abc" {
		t.Fatalf("got %q", got)
	}
}
