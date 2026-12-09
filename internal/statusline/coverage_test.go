package statusline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type payloadLeaf struct {
	name string
	path []any
}

func collectLeaves(node any, name string, path []any, leaves *[]payloadLeaf) {
	switch typed := node.(type) {
	case map[string]any:
		for key, child := range typed {
			childName := key
			if name != "" {
				childName = name + "." + key
			}
			collectLeaves(child, childName, append(append([]any{}, path...), key), leaves)
		}
	case []any:
		for index, child := range typed {
			collectLeaves(child, fmt.Sprintf("%s[%d]", name, index), append(append([]any{}, path...), index), leaves)
		}
	default:
		*leaves = append(*leaves, payloadLeaf{name: name, path: path})
	}
}

func changedValue(t *testing.T, value any) any {
	t.Helper()
	switch typed := value.(type) {
	case string:
		return typed + "X"
	case float64:
		return typed*2 + 1
	case bool:
		return !typed
	}
	t.Fatalf("no way to change a %T", value)
	return nil
}

func changeLeaf(t *testing.T, node any, path []any) {
	t.Helper()
	last := path[len(path)-1]
	for _, step := range path[:len(path)-1] {
		switch typed := node.(type) {
		case map[string]any:
			node = typed[step.(string)]
		case []any:
			node = typed[step.(int)]
		}
	}
	switch typed := node.(type) {
	case map[string]any:
		typed[last.(string)] = changedValue(t, typed[last.(string)])
	case []any:
		typed[last.(int)] = changedValue(t, typed[last.(int)])
	}
}

func everySegmentRendered(payload Payload) string {
	var rendered []string
	for _, kind := range Kinds() {
		for _, style := range kind.Styles {
			segment := Segment{Kind: kind.Name, Style: style.Name, Color: "auto", Text: "sample"}
			rendered = append(rendered, kind.Name+":"+style.Name+"="+RenderSegment(segment, payload, plainEnvironment()))
		}
	}
	return strings.Join(rendered, "\n")
}

func TestEveryDocumentedFieldChangesSomeSegment(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "full-payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	baselinePayload, err := ParsePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	baseline := everySegmentRendered(baselinePayload)
	var document any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	var leaves []payloadLeaf
	collectLeaves(document, "", nil, &leaves)
	sort.Slice(leaves, func(first, second int) bool { return leaves[first].name < leaves[second].name })
	if len(leaves) < 70 {
		t.Fatalf("the fixture should hold every documented field, found only %d", len(leaves))
	}
	shadowedFields := map[string]string{
		"cwd":                           "always equal to workspace.current_dir, which the directory segment prefers",
		"prompt_cache.caching_observed": "only tells a cold cache from caching being off, so it cannot matter while warm is true",
	}
	for _, leaf := range leaves {
		if _, shadowed := shadowedFields[leaf.name]; shadowed {
			continue
		}
		var changed any
		json.Unmarshal(raw, &changed)
		changeLeaf(t, changed, leaf.path)
		changedRaw, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		changedPayload, err := ParsePayload(changedRaw)
		if err != nil {
			t.Fatalf("%s: %v", leaf.name, err)
		}
		if everySegmentRendered(changedPayload) == baseline {
			t.Errorf("no segment shows %s", leaf.name)
		}
	}
}

func TestCwdIsUsedWhenWorkspaceCurrentDirIsMissing(t *testing.T) {
	payload, err := ParsePayload([]byte(`{"cwd": "/home/dev/code/tool"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, payload, Segment{Kind: "directory"}); got != "tool" {
		t.Fatalf("got %q", got)
	}
}

func TestNewSegmentsRenderTheirDocumentedFields(t *testing.T) {
	payload := loadPayload(t, "full-payload.json")
	cases := []struct {
		segment Segment
		want    string
	}{
		{Segment{Kind: "repo", Style: "full"}, "gitlab.com/acme/widget"},
		{Segment{Kind: "tokens"}, "240k in · 1.2k out"},
		{Segment{Kind: "tokens", Style: "input"}, "240k in"},
		{Segment{Kind: "tokens", Style: "output"}, "1.2k out"},
		{Segment{Kind: "tokens", Style: "breakdown"}, "8.5k new · 5k written · 226.5k cached · 1.2k out"},
		{Segment{Kind: "tokens", Style: "new"}, "8.5k new"},
		{Segment{Kind: "tokens", Style: "written"}, "5k written"},
		{Segment{Kind: "tokens", Style: "cached"}, "226.5k cached"},
		{Segment{Kind: "over200k"}, ">200k"},
		{Segment{Kind: "spend", Style: "reset"}, "spend 63% ↻30d00h"},
		{Segment{Kind: "spend", Style: "period"}, "monthly spend 63%"},
		{Segment{Kind: "cache", Style: "ttl"}, "cache 1h"},
		{Segment{Kind: "cache", Style: "expires"}, "cache ↻1h00m"},
		{Segment{Kind: "cacheStats"}, "2/14 missed"},
		{Segment{Kind: "cacheStats", Style: "requests"}, "14 requests"},
		{Segment{Kind: "cacheStats", Style: "misses"}, "2 misses"},
		{Segment{Kind: "cacheStats", Style: "rebuilds"}, "1 rebuild"},
		{Segment{Kind: "cacheStats", Style: "written"}, "352k written"},
		{Segment{Kind: "cacheStats", Style: "recached"}, "310.2k re-cached"},
		{Segment{Kind: "cacheStats", Style: "ifCold"}, "45k if cold"},
		{Segment{Kind: "cacheMiss"}, "miss 12m00s ago: tools changed, system prompt changed"},
		{Segment{Kind: "cacheMiss", Style: "time"}, "miss 12m00s ago"},
		{Segment{Kind: "cacheMiss", Style: "cause"}, "tools changed +2 -1, system prompt changed +340 chars"},
		{Segment{Kind: "cacheMiss", Style: "counts"}, "tools changed ×2, ttl expired 5m ×1"},
		{Segment{Kind: "prompt"}, "550e8400"},
		{Segment{Kind: "prompt", Style: "full"}, "550e8400-e29b-41d4-a716-446655440000"},
		{Segment{Kind: "transcript"}, "0f8c2a5e.jsonl"},
		{Segment{Kind: "transcript", Style: "path"}, "~/.claude/projects/widget/0f8c2a5e.jsonl"},
		{Segment{Kind: "worktree", Style: "branch"}, "worktree-my-feature"},
		{Segment{Kind: "worktree", Style: "path"}, "~/code/widget/.claude/worktrees/my-feature"},
		{Segment{Kind: "worktree", Style: "originalBranch"}, "main"},
		{Segment{Kind: "worktree", Style: "originalDir"}, "~/code/widget"},
		{Segment{Kind: "worktree", Style: "git"}, "feature-xyz"},
		{Segment{Kind: "addedDirs"}, "+2 dirs"},
		{Segment{Kind: "addedDirs", Style: "names"}, "shared, notes"},
		{Segment{Kind: "pr"}, "!1234 pending"},
	}
	for _, testCase := range cases {
		got := StripControlSequences(renderOne(t, payload, testCase.segment))
		if got != testCase.want {
			t.Errorf("%+v: got %q want %q", testCase.segment, got, testCase.want)
		}
	}
}

func TestPromptCacheThatNeverSawCachingIsShownAsOff(t *testing.T) {
	payload := loadPayload(t, "full-payload.json")
	payload.PromptCache.CachingObserved = false
	payload.PromptCache.Warm = false
	if got := StripControlSequences(renderOne(t, payload, Segment{Kind: "cache"})); got != "cache off" {
		t.Fatalf("got %q", got)
	}
}

func TestContextFallsBackToTokenCountsBeforeTheFirstResponse(t *testing.T) {
	early := loadPayload(t, "early-session.json")
	if !early.BeforeFirstResponse() {
		t.Fatal("a payload with no usage and no prompt cache precedes the first response")
	}
	for style, want := range map[string]string{"": "░░░░░░░░░░ 0%", "percent": "0%", "remaining": "100% left"} {
		if got := StripControlSequences(renderOne(t, early, Segment{Kind: "context", Style: style})); got != want {
			t.Errorf("context %q before the first response: got %q want %q", style, got, want)
		}
	}
	if loadPayload(t, "payload.json").BeforeFirstResponse() {
		t.Fatal("a payload with usage follows a response")
	}
	nullPercentage := loadPayload(t, "payload.json")
	nullPercentage.ContextWindow.UsedPercentage = nil
	nullPercentage.ContextWindow.RemainingPercentage = nil
	if got := StripControlSequences(renderOne(t, nullPercentage, Segment{Kind: "context", Style: "percent"})); got != "42%" {
		t.Errorf("a null percentage should fall back to tokens over window size: got %q", got)
	}
	if got := StripControlSequences(renderOne(t, nullPercentage, Segment{Kind: "context", Style: "remaining"})); got != "58% left" {
		t.Errorf("got %q", got)
	}
}

func TestContextPercentageStaysHiddenWithoutAWindowSize(t *testing.T) {
	fromTranscript, err := PayloadFromTranscript(filepath.Join("testdata", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{"", "percent", "remaining", "window"} {
		if got := renderOne(t, fromTranscript, Segment{Kind: "context", Style: style}); got != "" {
			t.Errorf("context %q without a window size: got %q", style, got)
		}
	}
	if got := StripControlSequences(renderOne(t, fromTranscript, Segment{Kind: "context", Style: "tokens"})); got != "44k" {
		t.Errorf("got %q", got)
	}
}

func TestEverySegmentThatCanBeEmptySaysWhen(t *testing.T) {
	fromTranscript, err := PayloadFromTranscript(filepath.Join("testdata", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	environment := plainEnvironment()
	environment.Git = func(string) (GitStatus, bool) { return GitStatus{}, false }
	for _, payload := range []Payload{loadPayload(t, "early-session.json"), fromTranscript} {
		for _, kind := range Kinds() {
			for _, style := range kind.Styles {
				segment := Segment{Kind: kind.Name, Style: style.Name, Text: "sample"}
				if RenderSegment(segment, payload, environment) == "" && kind.Absent == "" {
					t.Errorf("%s:%s can render nothing but does not say when", kind.Name, style.Name)
				}
			}
		}
	}
}

func TestExamplePayloadShowsEverySegment(t *testing.T) {
	payload := ExamplePayload(fixedNow)
	for _, kind := range Kinds() {
		for _, style := range kind.Styles {
			segment := Segment{Kind: kind.Name, Style: style.Name, Text: "sample"}
			if RenderSegment(segment, payload, plainEnvironment()) == "" {
				t.Errorf("the example payload leaves %s:%s empty", kind.Name, style.Name)
			}
		}
	}
}

func TestPromptCachePastItsExpiryIsShownAsCold(t *testing.T) {
	payload := loadPayload(t, "full-payload.json")
	expired := fixedNow.Unix() - 60
	payload.PromptCache.ExpiresAt = &expired
	for style, want := range map[string]string{"": "cache cold", "both": "cache cold 91%", "expires": "cache cold"} {
		if got := StripControlSequences(renderOne(t, payload, Segment{Kind: "cache", Style: style})); got != want {
			t.Errorf("cache %q after expiry: got %q want %q", style, got, want)
		}
	}
}
