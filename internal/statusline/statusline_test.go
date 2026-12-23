package statusline

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Unix(1800000000, 0)

func loadPayload(t *testing.T, name string) Payload {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := ParsePayload(data)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func plainEnvironment() Environment {
	return Environment{
		Now:  fixedNow,
		Home: "/home/dev",
		Git: func(directory string) (GitStatus, bool) {
			return GitStatus{Branch: "main", Staged: 2, Modified: 1, Untracked: 3}, true
		},
		Ponytail: func(string, string) (string, bool) { return "ultra", true },
	}
}

func renderOne(t *testing.T, payload Payload, segment Segment) string {
	t.Helper()
	return Render(Config{Lines: [][]Segment{{segment}}}, payload, plainEnvironment())
}

func TestEverySegmentRendersTheValueFromThePayload(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	cases := []struct {
		segment Segment
		want    string
	}{
		{Segment{Kind: "model"}, "Opus 5.5"},
		{Segment{Kind: "model", Style: "id"}, "claude-opus-5-5"},
		{Segment{Kind: "directory"}, "api"},
		{Segment{Kind: "directory", Style: "path"}, "~/code/widget/api"},
		{Segment{Kind: "directory", Style: "project"}, "widget"},
		{Segment{Kind: "git"}, "main"},
		{Segment{Kind: "git", Style: "status"}, "main +2 ~1 ?3"},
		{Segment{Kind: "repo"}, "acme/widget"},
		{Segment{Kind: "repo", Style: "name"}, "widget"},
		{Segment{Kind: "context"}, "█████░░░░░ 52%"},
		{Segment{Kind: "context", Style: "percent"}, "52%"},
		{Segment{Kind: "context", Style: "remaining"}, "48% left"},
		{Segment{Kind: "context", Style: "window"}, "42% of window"},
		{Segment{Kind: "context", Style: "tokens"}, "84k/200k"},
		{Segment{Kind: "cost"}, "$1.23"},
		{Segment{Kind: "duration"}, "1h02m"},
		{Segment{Kind: "duration", Style: "api"}, "2m05s"},
		{Segment{Kind: "lines"}, "+156 -23"},
		{Segment{Kind: "rate5h"}, "5h 24%"},
		{Segment{Kind: "rate5h", Style: "reset"}, "5h 24% ↻2h13m"},
		{Segment{Kind: "rate5h", Style: "bar"}, "5h ██░░░░░░░░ 24%"},
		{Segment{Kind: "rate7d", Style: "reset"}, "7d 91% ↻3d04h"},
		{Segment{Kind: "spend"}, "spend 63%"},
		{Segment{Kind: "spend", Style: "usd"}, "$314.12/$500.00"},
		{Segment{Kind: "cache"}, "cache warm"},
		{Segment{Kind: "cache", Style: "hit"}, "cache 91%"},
		{Segment{Kind: "cache", Style: "both"}, "cache warm 91%"},
		{Segment{Kind: "effort"}, "high"},
		{Segment{Kind: "thinking"}, "thinking"},
		{Segment{Kind: "fast"}, "fast"},
		{Segment{Kind: "session"}, "retry-logic"},
		{Segment{Kind: "session", Style: "id"}, "0f8c2a5e"},
		{Segment{Kind: "version"}, "v2.1.340"},
		{Segment{Kind: "outputStyle"}, "Explanatory"},
		{Segment{Kind: "outputStyle", Style: "always"}, "Explanatory"},
		{Segment{Kind: "vim"}, "NORMAL"},
		{Segment{Kind: "agent"}, "security-reviewer"},
		{Segment{Kind: "pr", Style: "number"}, "#1234"},
		{Segment{Kind: "pr"}, "#1234 pending"},
		{Segment{Kind: "worktree"}, "my-feature"},
		{Segment{Kind: "ponytail"}, "[PONYTAIL:ULTRA]"},
		{Segment{Kind: "ponytail", Style: "level"}, "ultra"},
		{Segment{Kind: "text", Text: "hello"}, "hello"},
		{Segment{Kind: "model", Prefix: "🤖 "}, "🤖 Opus 5.5"},
	}
	for _, testCase := range cases {
		got := StripControlSequences(renderOne(t, payload, testCase.segment))
		if got != testCase.want {
			t.Errorf("%+v: got %q want %q", testCase.segment, got, testCase.want)
		}
	}
}

func TestSegmentsWithoutDataRenderNothing(t *testing.T) {
	payload := loadPayload(t, "early-session.json")
	absent := []Segment{
		{Kind: "rate5h"}, {Kind: "rate7d"}, {Kind: "spend"}, {Kind: "cache"},
		{Kind: "effort"}, {Kind: "thinking"}, {Kind: "fast"}, {Kind: "session"},
		{Kind: "vim"}, {Kind: "agent"}, {Kind: "pr"}, {Kind: "worktree"}, {Kind: "repo"},
		{Kind: "outputStyle"}, {Kind: "lines"}, {Kind: "text"}, {Kind: "no-such-kind"},
	}
	for _, segment := range absent {
		if got := renderOne(t, payload, segment); got != "" {
			t.Errorf("%+v: expected nothing, got %q", segment, got)
		}
	}
	present := map[string]string{"window": "0% of window", "tokens": "0/1M"}
	for style, want := range present {
		if got := StripControlSequences(renderOne(t, payload, Segment{Kind: "context", Style: style})); got != want {
			t.Errorf("context %s: got %q want %q", style, got, want)
		}
	}
	if got := StripControlSequences(renderOne(t, payload, Segment{Kind: "cost"})); got != "$0.00" {
		t.Errorf("cost: got %q", got)
	}
}

func TestGitSegmentIsAbsentOutsideARepository(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	environment := plainEnvironment()
	environment.Git = func(string) (GitStatus, bool) { return GitStatus{}, false }
	if got := Render(Config{Lines: [][]Segment{{{Kind: "git"}}}}, payload, environment); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestPonytailSegmentShowsOnlyWhileThePluginIsInstalledAndOn(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	cases := []struct {
		level     string
		installed bool
		want      string
	}{
		{"full", true, "\x1b[32m[PONYTAIL]\x1b[0m"},
		{"lite", true, "\x1b[32m[PONYTAIL:LITE]\x1b[0m"},
		{"ultra", true, "\x1b[33m[PONYTAIL:ULTRA]\x1b[0m"},
		{"off", true, ""},
		{"", true, ""},
		{"full", false, ""},
	}
	for _, testCase := range cases {
		environment := plainEnvironment()
		environment.Ponytail = func(claudeConfigDirectory, projectDirectory string) (string, bool) {
			if claudeConfigDirectory != "/home/dev/.claude" || projectDirectory != "/home/dev/code/widget" {
				t.Errorf("asked about project %q in %q", projectDirectory, claudeConfigDirectory)
			}
			return testCase.level, testCase.installed
		}
		got := Render(Config{Lines: [][]Segment{{{Kind: "ponytail", Color: "auto"}}}}, payload, environment)
		if got != testCase.want {
			t.Errorf("level %q installed %v: got %q want %q", testCase.level, testCase.installed, got, testCase.want)
		}
	}
	environment := plainEnvironment()
	environment.Ponytail = nil
	if got := Render(Config{Lines: [][]Segment{{{Kind: "ponytail"}}}}, payload, environment); got != "" {
		t.Errorf("without a way to ask about Ponytail: got %q", got)
	}
}

func TestPonytailInReadsTheLevelPonytailKeepsForTheProject(t *testing.T) {
	const project = "/home/dev/code/widget"
	const projectLevelFile = "ponytail-modes/5e46ed710cfa95e556afdc53a9e2ffe2b0301868bfbf3bc95aad2141a0e7088c"
	installed := `{"version": 2, "plugins": {"harness@claude-harness": [{}], "ponytail@ponytail": [{"scope": "user"}]}}`
	withoutPonytail := `{"version": 2, "plugins": {"harness@claude-harness": [{}], "ponytail-lookalike@other": [{}]}}`
	cases := []struct {
		name          string
		plugins       string
		projectLevel  string
		sharedLevel   string
		askedProject  string
		wantLevel     string
		wantInstalled bool
	}{
		{"on in this project", installed, "ultra\n", "", project, "ultra", true},
		{"off in this project while another project left the shared file behind", installed, "", "full", project, "", true},
		{"a trailing slash names the same project", installed, "lite", "", project + "/", "lite", true},
		{"no project known falls back to the shared file", installed, "ultra", "full", "", "full", true},
		{"installed and off everywhere", installed, "", "", project, "", true},
		{"level files left behind by an uninstalled plugin", withoutPonytail, "full", "full", project, "", false},
		{"an unreadable plugin list", "not json", "full", "full", project, "", false},
	}
	for _, testCase := range cases {
		configDirectory := t.TempDir()
		os.MkdirAll(filepath.Join(configDirectory, "plugins"), 0o755)
		os.MkdirAll(filepath.Join(configDirectory, "ponytail-modes"), 0o755)
		os.WriteFile(filepath.Join(configDirectory, "plugins", "installed_plugins.json"), []byte(testCase.plugins), 0o644)
		if testCase.projectLevel != "" {
			os.WriteFile(filepath.Join(configDirectory, projectLevelFile), []byte(testCase.projectLevel), 0o644)
		}
		if testCase.sharedLevel != "" {
			os.WriteFile(filepath.Join(configDirectory, ".ponytail-active"), []byte(testCase.sharedLevel), 0o644)
		}
		level, isInstalled := PonytailIn("/no/such/fallback")(configDirectory, testCase.askedProject)
		if level != testCase.wantLevel || isInstalled != testCase.wantInstalled {
			t.Errorf("%s: got %q %v, want %q %v", testCase.name, level, isInstalled, testCase.wantLevel, testCase.wantInstalled)
		}
	}
	if level, isInstalled := PonytailIn("/no/such/fallback")(t.TempDir(), project); level != "" || isInstalled {
		t.Errorf("no plugin list at all: got %q %v", level, isInstalled)
	}
	fallbackDirectory := t.TempDir()
	os.MkdirAll(filepath.Join(fallbackDirectory, "plugins"), 0o755)
	os.WriteFile(filepath.Join(fallbackDirectory, "plugins", "installed_plugins.json"), []byte(installed), 0o644)
	os.WriteFile(filepath.Join(fallbackDirectory, ".ponytail-active"), []byte("lite"), 0o644)
	if level, isInstalled := PonytailIn(fallbackDirectory)("", ""); level != "lite" || !isInstalled {
		t.Errorf("a session whose config folder is unknown should use the fallback folder: got %q %v", level, isInstalled)
	}
}

func TestPayloadNamesTheClaudeConfigFolderItsTranscriptLivesIn(t *testing.T) {
	cases := map[string]string{
		"/home/dev/.claude/projects/widget/0f8c2a5e.jsonl":                    "/home/dev/.claude",
		"/home/dev/.config/loco/claude-code/projects/-src-app/1b2c3d4e.jsonl": "/home/dev/.config/loco/claude-code",
		"/tmp/somewhere/else/session.jsonl":                                   "",
		"":                                                                    "",
	}
	for transcriptPath, want := range cases {
		if got := (Payload{TranscriptPath: transcriptPath}).ClaudeConfigDirectory(); got != want {
			t.Errorf("%q: got %q want %q", transcriptPath, got, want)
		}
	}
}

func TestGitIsOnlyQueriedWhenAGitSegmentIsConfigured(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	queried := ""
	environment := plainEnvironment()
	environment.Git = func(directory string) (GitStatus, bool) {
		queried = directory
		return GitStatus{Branch: "main"}, true
	}
	Render(Config{Lines: [][]Segment{{{Kind: "model"}}}}, payload, environment)
	if queried != "" {
		t.Fatal("git was queried without a git segment")
	}
	Render(Config{Lines: [][]Segment{{{Kind: "git"}}}}, payload, environment)
	if queried != "/home/dev/code/widget/api" {
		t.Fatalf("git queried for %q", queried)
	}
}

func TestLinesSeparatorsAndEmptySegments(t *testing.T) {
	payload := loadPayload(t, "early-session.json")
	config := Config{
		Separator: " | ",
		Lines: [][]Segment{
			{{Kind: "model"}, {Kind: "vim"}, {Kind: "directory"}},
			{{Kind: "pr"}, {Kind: "agent"}},
			{{Kind: "cost"}},
		},
	}
	got := StripControlSequences(Render(config, payload, plainEnvironment()))
	if got != "Sonnet 5.5 | widget\n$0.00" {
		t.Fatalf("got %q", got)
	}
}

func TestColoursAreEmittedAsSGRSequences(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	got := renderOne(t, payload, Segment{Kind: "model", Color: "cyan", Bold: true})
	if got != "\x1b[1;36mOpus 5.5\x1b[0m" {
		t.Fatalf("got %q", got)
	}
	if got := renderOne(t, payload, Segment{Kind: "model"}); got != "Opus 5.5" {
		t.Fatalf("uncoloured segment should be plain, got %q", got)
	}
}

func TestAutomaticColourFollowsThresholds(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	cases := map[string]string{
		"context": "\x1b[32m",
		"rate7d":  "\x1b[31m",
		"cache":   "\x1b[32m",
	}
	for kind, wantPrefix := range cases {
		got := renderOne(t, payload, Segment{Kind: kind, Color: "auto"})
		if !strings.HasPrefix(got, wantPrefix) {
			t.Errorf("%s: got %q want prefix %q", kind, got, wantPrefix)
		}
	}
	used := 75.0
	payload.ContextWindow.UsedPercentage = &used
	if got := renderOne(t, payload, Segment{Kind: "context", Color: "auto"}); !strings.HasPrefix(got, "\x1b[33m") {
		t.Errorf("75%% should be yellow, got %q", got)
	}
}

func TestPullRequestIsAHyperlink(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	got := renderOne(t, payload, Segment{Kind: "pr", Style: "number"})
	want := "\x1b]8;;https://github.com/acme/widget/pull/1234\x07#1234\x1b]8;;\x07"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestExpiredRateLimitWindowsAreHidden(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	environment := plainEnvironment()
	environment.Now = time.Unix(1800007981, 0)
	config := Config{Lines: [][]Segment{{{Kind: "rate5h"}, {Kind: "rate7d"}}}}
	if got := StripControlSequences(Render(config, payload, environment)); got != "7d 91%" {
		t.Fatalf("got %q", got)
	}
}

func TestTrailingSegmentsAreDroppedToFitTheWidth(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	config := Config{Separator: " | ", Lines: [][]Segment{{{Kind: "model"}, {Kind: "directory", Style: "path"}, {Kind: "cost"}}}}
	environment := plainEnvironment()
	environment.MaxWidth = 30
	if got := StripControlSequences(Render(config, payload, environment)); got != "Opus 5.5 | ~/code/widget/api" {
		t.Fatalf("got %q", got)
	}
	environment.MaxWidth = 12
	if got := StripControlSequences(Render(config, payload, environment)); got != "Opus 5.5" {
		t.Fatalf("got %q", got)
	}
	environment.MaxWidth = 3
	if got := StripControlSequences(Render(config, payload, environment)); got != "Opus 5.5" {
		t.Fatalf("the first segment always stays, got %q", got)
	}
}

func TestDroppedSegmentsAreReportedInLayoutOrder(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	config := Config{Separator: " | ", Lines: [][]Segment{
		{{Kind: "model"}, {Kind: "text"}, {Kind: "directory", Style: "path"}, {Kind: "cost"}},
		{{Kind: "version"}},
	}}
	environment := plainEnvironment()
	environment.MaxWidth = 12
	dropped := Fit(config, payload, environment).Dropped
	if len(dropped) != 2 || dropped[0].Kind != "directory" || dropped[1].Kind != "cost" {
		t.Fatalf("only segments that have data and do not fit are dropped, got %+v", dropped)
	}
	environment.MaxWidth = 0
	if dropped := Fit(config, payload, environment).Dropped; len(dropped) != 0 {
		t.Fatalf("nothing is dropped without a width, got %+v", dropped)
	}
}

func TestFitReportsWhereEachSegmentIsShown(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	config := Config{Separator: " | ", Lines: [][]Segment{
		{{Kind: "text"}},
		{{Kind: "model", Bold: true}, {Kind: "text"}, {Kind: "text", Text: "日本"}, {Kind: "text", Text: "end"}},
	}}
	lines := Fit(config, payload, plainEnvironment()).Lines
	if len(lines) != 1 || lines[0].Index != 1 {
		t.Fatalf("only the second line has anything to show, got %+v", lines)
	}
	want := []ShownSegment{{Index: 0, Start: 0, Width: 8}, {Index: 2, Start: 11, Width: 4}, {Index: 3, Start: 18, Width: 3}}
	if !slices.Equal(lines[0].Shown, want) {
		t.Fatalf("got %+v want %+v", lines[0].Shown, want)
	}
}

func TestSeparatorColour(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	config := Config{Lines: [][]Segment{{{Kind: "text", Text: "a"}, {Kind: "text", Text: "b"}}}}
	if got := Render(config, payload, plainEnvironment()); got != "a\x1b[90m │ \x1b[0mb" {
		t.Fatalf("a separator is gray unless a colour is chosen, got %q", got)
	}
	config.SeparatorColor = "cyan"
	if got := Render(config, payload, plainEnvironment()); got != "a\x1b[36m │ \x1b[0mb" {
		t.Fatalf("got %q", got)
	}
}

func TestRowsAboveAndBelowSurviveClaudeCodesTrimming(t *testing.T) {
	payload := loadPayload(t, "payload.json")
	config := Config{PaddingAbove: 2, PaddingBelow: 1, Lines: [][]Segment{{{Kind: "text", Text: "a"}}, {{Kind: "text", Text: "b"}}}}
	got := Render(config, payload, plainEnvironment())
	if got != "\u2800\n\u2800\na\nb\n\u2800" {
		t.Fatalf("Claude Code drops empty and whitespace rows, so blank rows hold a blank braille cell, got %q", got)
	}
	config.Lines = [][]Segment{{{Kind: "text"}}}
	if got := Render(config, payload, plainEnvironment()); got != "" {
		t.Fatalf("a status line with nothing to show takes no rows, got %q", got)
	}
}

func TestLeftPaddingSurvivesClaudeCodesTrimming(t *testing.T) {
	config := Config{PaddingLeft: 3, Lines: [][]Segment{{{Kind: "text", Text: "a"}}, {{Kind: "text", Text: "b"}}}}
	if got := Render(config, loadPayload(t, "payload.json"), plainEnvironment()); got != "\x1b[0m   a\n\x1b[0m   b" {
		t.Fatalf("Claude Code trims plain leading spaces, so a reset code goes before them, got %q", got)
	}
}

func TestSidePaddingTakesWidthFromTheLine(t *testing.T) {
	segments := []Segment{{Kind: "text", Text: "12345"}, {Kind: "text", Text: "678"}}
	for _, testCase := range []struct{ left, right, dropped int }{{0, 0, 0}, {1, 0, 1}, {0, 1, 1}, {50, 50, 1}} {
		environment := plainEnvironment()
		environment.MaxWidth = 11
		config := Config{PaddingLeft: testCase.left, PaddingRight: testCase.right, Lines: [][]Segment{segments}}
		if dropped := Fit(config, loadPayload(t, "payload.json"), environment).Dropped; len(dropped) != testCase.dropped {
			t.Errorf("left %d right %d: dropped %d segments, want %d", testCase.left, testCase.right, len(dropped), testCase.dropped)
		}
	}
}

func TestLoadConfigReadsPaddingSafely(t *testing.T) {
	cases := map[string][4]int{
		`{"paddingLeft": 1, "paddingRight": 2, "paddingAbove": 3, "paddingBelow": 0, "lines": []}`:     {1, 2, 3, 0},
		`{"paddingLeft": -4, "paddingRight": 99, "paddingAbove": 99, "paddingBelow": -1, "lines": []}`: {0, MaxSidePadding, MaxVerticalPadding, 0},
		`{"verticalPadding": 2, "lines": []}`:                                                          {0, 0, 2, 2},
	}
	for content, want := range cases {
		path := filepath.Join(t.TempDir(), "statusline.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		config, _, err := LoadConfig(path)
		if got := [4]int{config.PaddingLeft, config.PaddingRight, config.PaddingAbove, config.PaddingBelow}; err != nil || got != want {
			t.Errorf("%s: got %v want %v (%v)", content, got, want, err)
		}
		if config.LegacyVerticalPadding != 0 {
			t.Errorf("%s: the old key should not be written back", content)
		}
	}
}

func TestMaxWidthFromColumns(t *testing.T) {
	cases := []struct {
		columns string
		padding int
		want    int
	}{{"80", 0, 76}, {"80", 2, 72}, {"", 0, 0}, {"abc", 0, 0}, {"3", 0, 0}}
	for _, testCase := range cases {
		if got := MaxWidthFromColumns(testCase.columns, testCase.padding); got != testCase.want {
			t.Errorf("%q padding %d: got %d want %d", testCase.columns, testCase.padding, got, testCase.want)
		}
	}
}

func TestFormatters(t *testing.T) {
	tokenCases := map[int64]string{0: "0", 999: "999", 1000: "1k", 15500: "15.5k", 84000: "84k", 200000: "200k", 1000000: "1M", 1250000: "1.2M"}
	for tokens, want := range tokenCases {
		if got := formatTokens(tokens); got != want {
			t.Errorf("formatTokens(%d) = %q want %q", tokens, got, want)
		}
	}
	durationCases := map[time.Duration]string{
		900 * time.Millisecond: "0s", 45 * time.Second: "45s", 125 * time.Second: "2m05s",
		3725 * time.Second: "1h02m", 273600 * time.Second: "3d04h",
	}
	for duration, want := range durationCases {
		if got := formatDuration(duration); got != want {
			t.Errorf("formatDuration(%v) = %q want %q", duration, got, want)
		}
	}
}

func TestParsePayloadRejectsNonJSON(t *testing.T) {
	if _, err := ParsePayload([]byte("not json")); err == nil {
		t.Fatal("expected an error")
	}
}

func TestConfigRoundTripAndDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "statusline.json")
	loaded, existed, err := LoadConfig(path)
	if err != nil || existed {
		t.Fatalf("missing file: existed=%v err=%v", existed, err)
	}
	if !reflect.DeepEqual(loaded, DefaultConfig()) {
		t.Fatal("a missing file should yield the default configuration")
	}
	custom := Config{Separator: " · ", Lines: [][]Segment{{{Kind: "model", Color: "cyan"}}, {{Kind: "text", Text: "x"}}}}
	if err := SaveConfig(path, custom); err != nil {
		t.Fatal(err)
	}
	reloaded, existed, err := LoadConfig(path)
	if err != nil || !existed || !reflect.DeepEqual(reloaded, custom) {
		t.Fatalf("got %+v existed=%v err=%v", reloaded, existed, err)
	}
}

func TestEveryKindIsDescribedAndRendersItsDefaultStyle(t *testing.T) {
	payload := loadPayload(t, "full-payload.json")
	for _, kind := range Kinds() {
		if kind.Title == "" || kind.Source == "" {
			t.Errorf("%s lacks a title or data source description", kind.Name)
		}
		segment := Segment{Kind: kind.Name, Text: "sample"}
		if got := renderOne(t, payload, segment); got == "" {
			t.Errorf("%s renders nothing with a full payload", kind.Name)
		}
		for _, style := range kind.Styles {
			segment.Style = style.Name
			if got := renderOne(t, payload, segment); got == "" {
				t.Errorf("%s style %s renders nothing with a full payload", kind.Name, style.Name)
			}
		}
	}
}

func TestCaptureRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "last-payload.json")
	raw, _ := os.ReadFile("testdata/payload.json")
	if err := Capture(path, raw); err != nil {
		t.Fatal(err)
	}
	payload, capturedAt, err := LoadCaptured(path)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Model.DisplayName != "Opus 5.5" || capturedAt.IsZero() {
		t.Fatalf("got %+v at %v", payload.Model, capturedAt)
	}
}

func TestPayloadFromTranscriptUsesTheLastMainConversationResponse(t *testing.T) {
	payload, err := PayloadFromTranscript(filepath.Join("testdata", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if payload.Model.ID != "claude-opus-5-5" || payload.Model.DisplayName != "" {
		t.Fatalf("model %+v", payload.Model)
	}
	if payload.SessionID != "aaaa1111-2222-3333-4444-555566667777" || payload.Version != "2.1.340" {
		t.Fatalf("session %q version %q", payload.SessionID, payload.Version)
	}
	if payload.Workspace.CurrentDir != "/home/dev/code/widget/api" || payload.Workspace.ProjectDir != "/home/dev/code/widget" {
		t.Fatalf("workspace %+v", payload.Workspace)
	}
	if payload.ContextWindow.TotalInputTokens == nil || *payload.ContextWindow.TotalInputTokens != 44012 {
		t.Fatalf("input tokens %v", payload.ContextWindow.TotalInputTokens)
	}
	if *payload.ContextWindow.TotalOutputTokens != 650 {
		t.Fatalf("output tokens %v", *payload.ContextWindow.TotalOutputTokens)
	}
	if payload.ContextWindow.UsedPercentage != nil || payload.ContextWindow.ContextWindowSize != nil {
		t.Fatal("values a transcript cannot provide must stay absent")
	}
	if payload.Cost.TotalCostUSD != nil || payload.RateLimits != nil {
		t.Fatal("cost and rate limits are not in a transcript")
	}
}

func TestNewestTranscriptPicksTheMostRecentlyModifiedFile(t *testing.T) {
	root := t.TempDir()
	older := filepath.Join(root, "projects", "one", "old.jsonl")
	newer := filepath.Join(root, "projects", "two", "new.jsonl")
	for _, path := range []string{older, newer} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("{}\n"), 0o644)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(older, past, past)
	if got := NewestTranscript(filepath.Join(root, "projects")); got != newer {
		t.Fatalf("got %q", got)
	}
	if got := NewestTranscript(filepath.Join(root, "missing")); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestExamplePayloadFillsEveryOptionalSection(t *testing.T) {
	payload := ExamplePayload(fixedNow)
	if payload.RateLimits == nil || payload.PR == nil || payload.Vim == nil || payload.Agent == nil || payload.Worktree == nil || payload.PromptCache == nil {
		t.Fatal("the example payload should exercise every optional section")
	}
	if payload.RateLimits.FiveHour.ResetsAt <= fixedNow.Unix() {
		t.Fatal("example reset times must lie in the future")
	}
}

func TestParseGitStatus(t *testing.T) {
	output := "# branch.oid 1234567890abcdef\n# branch.head main\n" +
		"1 M. N... 100644 100644 100644 a b file1\n" +
		"1 .M N... 100644 100644 100644 a b file2\n" +
		"1 MM N... 100644 100644 100644 a b file3\n" +
		"2 R. N... 100644 100644 100644 a b R100 new\told\n" +
		"u UU N... 100644 100644 100644 100644 a b c file4\n" +
		"? untracked.txt\n"
	want := GitStatus{Branch: "main", Staged: 3, Modified: 3, Untracked: 1}
	if got := parseGitStatus(output); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	detached := parseGitStatus("# branch.oid abcdef1234567890\n# branch.head (detached)\n")
	if detached.Branch != "abcdef1" {
		t.Fatalf("detached head should show the short commit, got %q", detached.Branch)
	}
}

func TestEachNamedSettingsFileGetsItsOwnLayoutAndCapturedPayload(t *testing.T) {
	defaultConfig, defaultCapture := "/home/me/.config/cc-settings/statusline.json", "/home/me/.cache/cc-settings/last-payload.json"
	loco := NamedConfigPath(defaultConfig, "/home/me/src/loco/claude-code/settings.json")
	other := NamedConfigPath(defaultConfig, "/home/me/src/other/claude-code/settings.json")
	if loco == other || loco == defaultConfig {
		t.Fatalf("layouts must differ: %q %q", loco, other)
	}
	if loco != NamedConfigPath(defaultConfig, "/home/me/src/loco/claude-code/../claude-code/settings.json") {
		t.Fatal("the same settings file must always get the same layout")
	}
	if filepath.Dir(loco) != "/home/me/.config/cc-settings/statuslines" || !strings.HasPrefix(filepath.Base(loco), "claude-code-settings-") || !strings.HasSuffix(loco, ".json") {
		t.Fatalf("layout path %q", loco)
	}
	if got := CapturePathFor(defaultConfig, defaultCapture, defaultConfig); got != defaultCapture {
		t.Fatalf("Claude Code's own layout keeps its captured payload: %q", got)
	}
	locoCapture, otherCapture := CapturePathFor(defaultConfig, defaultCapture, loco), CapturePathFor(defaultConfig, defaultCapture, other)
	if locoCapture == defaultCapture || locoCapture == otherCapture || filepath.Dir(locoCapture) != filepath.Dir(defaultCapture) {
		t.Fatalf("captured payloads must differ and stay in the cache: %q %q", locoCapture, otherCapture)
	}
}
