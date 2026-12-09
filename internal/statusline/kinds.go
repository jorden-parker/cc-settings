package statusline

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	absentBeforeFirstResponse = "Absent until the session's first response."
	absentFromTranscript      = "Claude Code sends it from the session's start; only a preview rebuilt from a transcript lacks it."
)

func countedTokens(tokens int64, label string) string {
	return formatTokens(tokens) + " " + label
}

func missCauseDetail(cause *MissCause) string {
	described := make([]string, len(cause.Causes))
	for index, name := range cause.Causes {
		described[index] = spacedName(name)
		switch {
		case name == "tools_changed" && cause.ToolsAdded != nil && cause.ToolsRemoved != nil:
			described[index] += fmt.Sprintf(" +%d -%d", *cause.ToolsAdded, *cause.ToolsRemoved)
		case name == "system_prompt_changed" && cause.SystemCharDelta != nil:
			described[index] += fmt.Sprintf(" %+d chars", *cause.SystemCharDelta)
		}
	}
	return strings.Join(described, ", ")
}

func missCauseNames(cause *MissCause) string {
	names := make([]string, len(cause.Causes))
	for index, name := range cause.Causes {
		names[index] = spacedName(name)
	}
	return strings.Join(names, ", ")
}

func missCauseCounts(counts map[string]int64) string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Slice(names, func(first, second int) bool {
		if counts[names[first]] != counts[names[second]] {
			return counts[names[first]] > counts[names[second]]
		}
		return names[first] < names[second]
	})
	described := make([]string, len(names))
	for index, name := range names {
		described[index] = fmt.Sprintf("%s ×%d", spacedName(name), counts[name])
	}
	return strings.Join(described, ", ")
}

var kindDefinitions = []kindDefinition{
	{
		info: KindInfo{Name: "model", Title: "Model", Source: "model.display_name, model.id",
			Styles: []StyleInfo{{"", "display name"}, {"id", "model ID"}}},
		render: func(r *renderer, style string) rendering {
			if style == "id" || r.payload.Model.DisplayName == "" {
				return rendering{text: r.payload.Model.ID}
			}
			return rendering{text: r.payload.Model.DisplayName}
		},
	},
	{
		info: KindInfo{Name: "directory", Title: "Directory", Source: "workspace.current_dir, workspace.project_dir, cwd",
			Styles: []StyleInfo{{"", "current folder name"}, {"path", "full path, ~ for home"}, {"project", "project folder name"}}},
		render: func(r *renderer, style string) rendering {
			current := r.payload.currentDirectory()
			if current == "" {
				return rendering{}
			}
			switch style {
			case "path":
				return rendering{text: r.homeRelative(current)}
			case "project":
				if r.payload.Workspace.ProjectDir != "" {
					return rendering{text: filepath.Base(r.payload.Workspace.ProjectDir)}
				}
			}
			return rendering{text: filepath.Base(current)}
		},
	},
	{
		info: KindInfo{Name: "git", Title: "Git branch", Source: "git status run in workspace.current_dir (not part of Claude Code's data)",
			Absent: "Hidden when the session's directory is not inside a git repository.",
			Styles: []StyleInfo{{"", "branch"}, {"status", "branch with +staged ~modified ?untracked"}}},
		render: func(r *renderer, style string) rendering {
			status, found := r.gitStatus()
			if !found || status.Branch == "" {
				return rendering{}
			}
			text := status.Branch
			if style == "status" {
				if status.Staged > 0 {
					text += fmt.Sprintf(" +%d", status.Staged)
				}
				if status.Modified > 0 {
					text += fmt.Sprintf(" ~%d", status.Modified)
				}
				if status.Untracked > 0 {
					text += fmt.Sprintf(" ?%d", status.Untracked)
				}
			}
			return rendering{text: text}
		},
	},
	{
		info: KindInfo{Name: "repo", Title: "Repository", Source: "workspace.repo.host, workspace.repo.owner, workspace.repo.name",
			Absent: "Absent outside a git repository and when the repository has no origin remote.",
			Styles: []StyleInfo{{"", "owner/name"}, {"name", "name"}, {"full", "host/owner/name"}}},
		render: func(r *renderer, style string) rendering {
			repository := r.payload.Workspace.Repo
			if repository == nil || repository.Name == "" {
				return rendering{}
			}
			parts := []string{repository.Owner, repository.Name}
			switch style {
			case "name":
				parts = []string{repository.Name}
			case "full":
				parts = []string{repository.Host, repository.Owner, repository.Name}
			}
			var present []string
			for _, part := range parts {
				if part != "" {
					present = append(present, part)
				}
			}
			return rendering{text: strings.Join(present, "/")}
		},
	},
	{
		info: KindInfo{Name: "context", Title: "Context window", AutoColor: true,
			Source: "context_window.used_percentage (share of the auto-compact window), remaining_percentage, total_input_tokens, context_window_size",
			Absent: "Needs context_window.context_window_size. Claude Code always sends it; only a preview rebuilt from a transcript lacks it. " +
				"Before a session's first response the percentage is null and is shown as 0%.",
			Styles: []StyleInfo{{"", "bar and percent used"}, {"percent", "percent used"}, {"remaining", "percent left"},
				{"window", "percent of the model's full window"}, {"tokens", "tokens used / window size"}}},
		render: func(r *renderer, style string) rendering {
			window := r.payload.ContextWindow
			switch style {
			case "window":
				if window.TotalInputTokens == nil || window.ContextWindowSize == nil || *window.ContextWindowSize == 0 {
					return rendering{}
				}
				share := float64(*window.TotalInputTokens) * 100 / float64(*window.ContextWindowSize)
				return rendering{text: percentText(share) + " of window", autoColor: thresholdColor(share)}
			case "tokens":
				if window.TotalInputTokens == nil {
					return rendering{}
				}
				text := formatTokens(*window.TotalInputTokens)
				color := ""
				if window.ContextWindowSize != nil && *window.ContextWindowSize > 0 {
					text += "/" + formatTokens(*window.ContextWindowSize)
					color = thresholdColor(float64(*window.TotalInputTokens) * 100 / float64(*window.ContextWindowSize))
				}
				return rendering{text: text, autoColor: color}
			}
			used, known := r.contextUsedPercentage()
			if !known {
				return rendering{}
			}
			switch style {
			case "remaining":
				remaining := 100 - used
				if window.RemainingPercentage != nil {
					remaining = *window.RemainingPercentage
				}
				return rendering{text: percentText(remaining) + " left", autoColor: thresholdColor(100 - remaining)}
			case "percent":
				return rendering{text: percentText(used), autoColor: thresholdColor(used)}
			}
			return rendering{text: bar(used) + " " + percentText(used), autoColor: thresholdColor(used)}
		},
	},
	{
		info: KindInfo{Name: "tokens", Title: "Token counts",
			Source: "context_window.total_input_tokens, total_output_tokens, current_usage (the last request: uncached input, cache writes, cache reads, output)",
			Absent: "The last-request counts are null until the session's first response, and after /compact until the next one.",
			Styles: []StyleInfo{{"", "input and output in context"}, {"input", "input tokens in context"}, {"output", "output tokens of the last response"},
				{"breakdown", "last request: new, written, cached, output"}, {"new", "last request: uncached input"},
				{"written", "last request: written to the cache"}, {"cached", "last request: read from the cache"}}},
		render: func(r *renderer, style string) rendering {
			window := r.payload.ContextWindow
			usage := window.CurrentUsage
			switch style {
			case "breakdown", "new", "written", "cached":
				if usage == nil {
					return rendering{}
				}
				fresh := countedTokens(usage.InputTokens, "new")
				written := countedTokens(usage.CacheCreationInputTokens, "written")
				cached := countedTokens(usage.CacheReadInputTokens, "cached")
				switch style {
				case "new":
					return rendering{text: fresh}
				case "written":
					return rendering{text: written}
				case "cached":
					return rendering{text: cached}
				}
				return rendering{text: strings.Join([]string{fresh, written, cached, countedTokens(usage.OutputTokens, "out")}, " · ")}
			}
			var parts []string
			if window.TotalInputTokens != nil && style != "output" {
				parts = append(parts, countedTokens(*window.TotalInputTokens, "in"))
			}
			if window.TotalOutputTokens != nil && style != "input" {
				parts = append(parts, countedTokens(*window.TotalOutputTokens, "out"))
			}
			return rendering{text: strings.Join(parts, " · ")}
		},
	},
	{
		info: KindInfo{Name: "over200k", Title: "Over 200k tokens", AutoColor: true, Source: "exceeds_200k_tokens",
			Absent: "Shown only while the last response's input, cache and output tokens together exceed 200k, whatever the window size.",
			Styles: single("shown while over")},
		render: func(r *renderer, style string) rendering {
			if !r.payload.Exceeds200KTokens {
				return rendering{}
			}
			return rendering{text: ">200k", autoColor: "yellow"}
		},
	},
	{
		info: KindInfo{Name: "cost", Title: "Session cost", Source: "cost.total_cost_usd (client-side estimate at list price)",
			Absent: absentFromTranscript, Styles: single("US dollars")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Cost.TotalCostUSD == nil {
				return rendering{}
			}
			return rendering{text: fmt.Sprintf("$%.2f", *r.payload.Cost.TotalCostUSD)}
		},
	},
	{
		info: KindInfo{Name: "duration", Title: "Duration", Source: "cost.total_duration_ms, cost.total_api_duration_ms",
			Absent: absentFromTranscript,
			Styles: []StyleInfo{{"", "session wall-clock time"}, {"api", "time waiting for the API"}}},
		render: func(r *renderer, style string) rendering {
			milliseconds := r.payload.Cost.TotalDurationMS
			if style == "api" {
				milliseconds = r.payload.Cost.TotalAPIDurationMS
			}
			if milliseconds == nil {
				return rendering{}
			}
			return rendering{text: formatDuration(time.Duration(*milliseconds) * time.Millisecond)}
		},
	},
	{
		info: KindInfo{Name: "lines", Title: "Lines changed", Source: "cost.total_lines_added, cost.total_lines_removed",
			Absent: "Hidden until the session has added or removed a line.", Styles: single("+added -removed")},
		render: func(r *renderer, style string) rendering {
			added, removed := r.payload.Cost.TotalLinesAdded, r.payload.Cost.TotalLinesRemoved
			if added == nil || removed == nil || (*added == 0 && *removed == 0) {
				return rendering{}
			}
			return rendering{text: fmt.Sprintf("+%d -%d", *added, *removed)}
		},
	},
	{
		info: KindInfo{Name: "rate5h", Title: "5-hour limit", AutoColor: true,
			Source: "rate_limits.five_hour.used_percentage, rate_limits.five_hour.resets_at",
			Absent: "Only for claude.ai Pro, Max and Ultra subscribers, and only after the session's first response. Claude Code drops the window once its reset time passes.",
			Styles: []StyleInfo{{"", "percent used"}, {"reset", "percent and time until reset"}, {"bar", "bar and percent"}}},
		render: func(r *renderer, style string) rendering {
			if r.payload.RateLimits == nil {
				return rendering{}
			}
			return r.rateWindow("5h", r.payload.RateLimits.FiveHour, style)
		},
	},
	{
		info: KindInfo{Name: "rate7d", Title: "7-day limit", AutoColor: true,
			Source: "rate_limits.seven_day.used_percentage, rate_limits.seven_day.resets_at",
			Absent: "Only for claude.ai Pro, Max and Ultra subscribers, and only after the session's first response. Claude Code drops the window once its reset time passes.",
			Styles: []StyleInfo{{"", "percent used"}, {"reset", "percent and time until reset"}, {"bar", "bar and percent"}}},
		render: func(r *renderer, style string) rendering {
			if r.payload.RateLimits == nil {
				return rendering{}
			}
			return r.rateWindow("7d", r.payload.RateLimits.SevenDay, style)
		},
	},
	{
		info: KindInfo{Name: "spend", Title: "Spend limit", AutoColor: true,
			Source: "rate_limits.spend_limit.used_percentage, resets_at, used_usd, limit_usd, period",
			Absent: "Only behind a Claude apps gateway that sets a spend limit for you, after the session's first response.",
			Styles: []StyleInfo{{"", "percent used"}, {"usd", "dollars used / limit"}, {"reset", "percent and time until reset"}, {"period", "period and percent"}}},
		render: func(r *renderer, style string) rendering {
			if r.payload.RateLimits == nil || r.payload.RateLimits.SpendLimit == nil {
				return rendering{}
			}
			limit := r.payload.RateLimits.SpendLimit
			if limit.ResetsAt < r.environment.Now.Unix() {
				return rendering{}
			}
			color := thresholdColor(limit.UsedPercentage)
			text := "spend " + percentText(limit.UsedPercentage)
			switch {
			case style == "usd" && limit.UsedUSD != nil && limit.LimitUSD != nil:
				text = fmt.Sprintf("$%.2f/$%.2f", *limit.UsedUSD, *limit.LimitUSD)
			case style == "reset":
				text += " " + r.untilText(limit.ResetsAt)
			case style == "period" && limit.Period != "":
				text = limit.Period + " " + text
			}
			return rendering{text: text, autoColor: color}
		},
	},
	{
		info: KindInfo{Name: "cache", Title: "Prompt cache", AutoColor: true,
			Source: "prompt_cache.warm, caching_observed, hit_ratio, ttl, expires_at",
			Absent: absentBeforeFirstResponse + " Needs Claude Code v2.1.251 or later.",
			Styles: []StyleInfo{{"", "warm, cold or off"}, {"hit", "hit ratio"}, {"both", "state and hit ratio"},
				{"ttl", "cache lifetime"}, {"expires", "time until it goes cold"}}},
		render: func(r *renderer, style string) rendering {
			cache := r.payload.PromptCache
			if cache == nil {
				return rendering{}
			}
			expired := cache.ExpiresAt != nil && *cache.ExpiresAt <= r.environment.Now.Unix()
			state, color := "cold", "yellow"
			switch {
			case cache.Warm && !expired:
				state, color = "warm", "green"
			case !cache.CachingObserved:
				state, color = "off", "gray"
			}
			ratio := ""
			if cache.HitRatio != nil {
				ratio = percentText(*cache.HitRatio * 100)
			}
			switch style {
			case "hit":
				if ratio == "" {
					return rendering{}
				}
				return rendering{text: "cache " + ratio, autoColor: color}
			case "both":
				return rendering{text: strings.TrimSpace("cache " + state + " " + ratio), autoColor: color}
			case "ttl":
				if cache.TTL == "" {
					return rendering{}
				}
				return rendering{text: "cache " + cache.TTL, autoColor: color}
			case "expires":
				if cache.ExpiresAt == nil {
					return rendering{}
				}
				if expired {
					return rendering{text: "cache cold", autoColor: color}
				}
				return rendering{text: "cache " + r.untilText(*cache.ExpiresAt), autoColor: color}
			}
			return rendering{text: "cache " + state, autoColor: color}
		},
	},
	{
		info: KindInfo{Name: "cacheStats", Title: "Prompt cache counts", AutoColor: true,
			Source: "prompt_cache.requests, misses, expected_rebuilds, cache_write_tokens, miss_recache_tokens, recache_tokens_if_cold",
			Absent: absentBeforeFirstResponse + " The if-cold count is also null right after a compaction.",
			Styles: []StyleInfo{{"", "misses / requests"}, {"requests", "requests"}, {"misses", "misses"}, {"rebuilds", "expected rebuilds"},
				{"written", "tokens written to the cache"}, {"recached", "tokens re-cached by misses"}, {"ifCold", "tokens to re-cache if it goes cold"}}},
		render: func(r *renderer, style string) rendering {
			cache := r.payload.PromptCache
			if cache == nil {
				return rendering{}
			}
			missColor := "green"
			if cache.Misses > 0 {
				missColor = "yellow"
			}
			switch style {
			case "requests":
				return rendering{text: plural(cache.Requests, "request", "requests")}
			case "misses":
				return rendering{text: plural(cache.Misses, "miss", "misses"), autoColor: missColor}
			case "rebuilds":
				return rendering{text: plural(cache.ExpectedRebuilds, "rebuild", "rebuilds")}
			case "written":
				return rendering{text: countedTokens(cache.CacheWriteTokens, "written")}
			case "recached":
				return rendering{text: countedTokens(cache.MissRecacheTokens, "re-cached"), autoColor: missColor}
			case "ifCold":
				if cache.RecacheTokensIfCold == nil {
					return rendering{}
				}
				return rendering{text: countedTokens(*cache.RecacheTokensIfCold, "if cold")}
			}
			return rendering{text: fmt.Sprintf("%d/%d missed", cache.Misses, cache.Requests), autoColor: missColor}
		},
	},
	{
		info: KindInfo{Name: "cacheMiss", Title: "Last cache miss",
			Source: "prompt_cache.last_miss_at, last_miss_cause, miss_causes",
			Absent: "Hidden until the session's first cache miss. The cause is also empty when Claude Code could not identify one. Needs v2.1.260 or later.",
			Styles: []StyleInfo{{"", "time since and cause"}, {"time", "time since"}, {"cause", "cause with detail"}, {"counts", "misses per cause"}}},
		render: func(r *renderer, style string) rendering {
			cache := r.payload.PromptCache
			if cache == nil {
				return rendering{}
			}
			switch style {
			case "cause":
				if cache.LastMissCause == nil {
					return rendering{}
				}
				return rendering{text: missCauseDetail(cache.LastMissCause)}
			case "counts":
				return rendering{text: missCauseCounts(cache.MissCauses)}
			}
			if cache.LastMissAt == nil {
				return rendering{}
			}
			sinceMiss := max(0, r.environment.Now.Sub(time.Unix(*cache.LastMissAt, 0)))
			text := "miss " + formatDuration(sinceMiss) + " ago"
			if style != "time" && cache.LastMissCause != nil && len(cache.LastMissCause.Causes) > 0 {
				text += ": " + missCauseNames(cache.LastMissCause)
			}
			return rendering{text: text}
		},
	},
	{
		info: KindInfo{Name: "effort", Title: "Effort level", Source: "effort.level",
			Absent: "Absent when the current model has no effort parameter.", Styles: single("level")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Effort == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Effort.Level}
		},
	},
	{
		info: KindInfo{Name: "thinking", Title: "Thinking", Source: "thinking.enabled",
			Absent: "Shown only while extended thinking is on.", Styles: single("shown while on")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Thinking == nil || !r.payload.Thinking.Enabled {
				return rendering{}
			}
			return rendering{text: "thinking"}
		},
	},
	{
		info: KindInfo{Name: "fast", Title: "Fast mode", Source: "fast_mode",
			Absent: "Shown only while fast mode is on.", Styles: single("shown while on")},
		render: func(r *renderer, style string) rendering {
			if !r.payload.FastMode {
				return rendering{}
			}
			return rendering{text: "fast"}
		},
	},
	{
		info: KindInfo{Name: "session", Title: "Session", Source: "session_name, session_id",
			Absent: "The name is absent until you name the session with --name or /rename, or Claude Code generates a title for it.",
			Styles: []StyleInfo{{"", "session name"}, {"id", "first 8 characters of the ID"}, {"fullId", "full ID"}}},
		render: func(r *renderer, style string) rendering {
			switch style {
			case "id":
				return rendering{text: firstCharacters(r.payload.SessionID, 8)}
			case "fullId":
				return rendering{text: r.payload.SessionID}
			}
			return rendering{text: r.payload.SessionName}
		},
	},
	{
		info: KindInfo{Name: "prompt", Title: "Prompt ID", Source: "prompt_id",
			Absent: "Absent until the session's first user input.",
			Styles: []StyleInfo{{"", "first 8 characters"}, {"full", "full ID"}}},
		render: func(r *renderer, style string) rendering {
			if style == "full" {
				return rendering{text: r.payload.PromptID}
			}
			return rendering{text: firstCharacters(r.payload.PromptID, 8)}
		},
	},
	{
		info: KindInfo{Name: "transcript", Title: "Transcript file", Source: "transcript_path",
			Styles: []StyleInfo{{"", "file name"}, {"path", "full path, ~ for home"}}},
		render: func(r *renderer, style string) rendering {
			path := r.payload.TranscriptPath
			if path == "" {
				return rendering{}
			}
			if style == "path" {
				return rendering{text: r.homeRelative(path)}
			}
			return rendering{text: filepath.Base(path)}
		},
	},
	{
		info: KindInfo{Name: "version", Title: "Claude Code version", Source: "version", Styles: single("version")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Version == "" {
				return rendering{}
			}
			return rendering{text: "v" + r.payload.Version}
		},
	},
	{
		info: KindInfo{Name: "outputStyle", Title: "Output style", Source: "output_style.name",
			Absent: "The first style hides the segment while the output style is \"default\". A preview rebuilt from a transcript has no output style.",
			Styles: []StyleInfo{{"", "hidden while default"}, {"always", "always shown"}}},
		render: func(r *renderer, style string) rendering {
			name := r.payload.OutputStyle.Name
			if style != "always" && name == "default" {
				return rendering{}
			}
			return rendering{text: name}
		},
	},
	{
		info: KindInfo{Name: "vim", Title: "Vim mode", Source: "vim.mode",
			Absent: "Only with vim mode enabled.", Styles: single("mode")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Vim == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Vim.Mode}
		},
	},
	{
		info: KindInfo{Name: "agent", Title: "Agent", Source: "agent.name",
			Absent: "Only when Claude Code runs with the --agent flag or an agent setting.", Styles: single("name")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Agent == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Agent.Name}
		},
	},
	{
		info: KindInfo{Name: "pr", Title: "Pull request", AutoColor: true,
			Source: "pr.number, pr.review_state, pr.url (as a link), pr.kind",
			Absent: "Only while the current branch has an open pull request or merge request.",
			Styles: []StyleInfo{{"", "number and review state"}, {"number", "number"}}},
		render: func(r *renderer, style string) rendering {
			pullRequest := r.payload.PR
			if pullRequest == nil {
				return rendering{}
			}
			marker := "#"
			if pullRequest.Kind == "mr" {
				marker = "!"
			}
			text := marker + strconv.FormatInt(pullRequest.Number, 10)
			if style != "number" && pullRequest.ReviewState != "" {
				text += " " + spacedName(pullRequest.ReviewState)
			}
			color := map[string]string{"approved": "green", "pending": "yellow", "changes_requested": "red", "draft": "gray"}[pullRequest.ReviewState]
			return rendering{text: text, autoColor: color, link: pullRequest.URL}
		},
	},
	{
		info: KindInfo{Name: "worktree", Title: "Worktree",
			Source: "worktree.name, path, branch, original_cwd, original_branch, workspace.git_worktree",
			Absent: "The worktree.* fields appear only in a worktree session, and its branch names are absent for hook-based worktrees. workspace.git_worktree appears only inside a linked git worktree.",
			Styles: []StyleInfo{{"", "worktree session name"}, {"branch", "worktree branch"}, {"path", "worktree path, ~ for home"},
				{"originalBranch", "branch before entering"}, {"originalDir", "directory before entering"}, {"git", "linked git worktree name"}}},
		render: func(r *renderer, style string) rendering {
			if style == "git" {
				return rendering{text: r.payload.Workspace.GitWorktree}
			}
			worktree := r.payload.Worktree
			if worktree == nil {
				return rendering{}
			}
			switch style {
			case "branch":
				return rendering{text: worktree.Branch}
			case "path":
				return rendering{text: r.homeRelative(worktree.Path)}
			case "originalBranch":
				return rendering{text: worktree.OriginalBranch}
			case "originalDir":
				return rendering{text: r.homeRelative(worktree.OriginalCwd)}
			}
			return rendering{text: worktree.Name}
		},
	},
	{
		info: KindInfo{Name: "addedDirs", Title: "Added directories", Source: "workspace.added_dirs",
			Absent: "Hidden until a directory is added with /add-dir or --add-dir.",
			Styles: []StyleInfo{{"", "count"}, {"names", "folder names"}}},
		render: func(r *renderer, style string) rendering {
			directories := r.payload.Workspace.AddedDirs
			if len(directories) == 0 {
				return rendering{}
			}
			if style == "names" {
				names := make([]string, len(directories))
				for index, directory := range directories {
					names[index] = filepath.Base(directory)
				}
				return rendering{text: strings.Join(names, ", ")}
			}
			return rendering{text: "+" + plural(int64(len(directories)), "dir", "dirs")}
		},
	},
	{
		info: KindInfo{Name: "ponytail", Title: "Ponytail level", AutoColor: true,
			Source: "the level the Ponytail plugin keeps for workspace.project_dir in the session's Claude Code config folder, found from transcript_path (not part of Claude Code's data)",
			Absent: "Hidden when the Ponytail plugin is not installed or its level is off in this project.",
			Styles: []StyleInfo{{"", "badge, as Ponytail's own status line draws it"}, {"level", "level name"}}},
		render: func(r *renderer, style string) rendering {
			if r.environment.Ponytail == nil {
				return rendering{}
			}
			level, isInstalled := r.environment.Ponytail(r.payload.ClaudeConfigDirectory(), r.payload.Workspace.ProjectDir)
			if !isInstalled || level == "" || level == "off" {
				return rendering{}
			}
			color := "green"
			if level == "ultra" {
				color = "yellow"
			}
			switch {
			case style == "level":
				return rendering{text: level, autoColor: color}
			case level == "full":
				return rendering{text: "[PONYTAIL]", autoColor: color}
			}
			return rendering{text: "[PONYTAIL:" + strings.ToUpper(level) + "]", autoColor: color}
		},
	},
	{
		info: KindInfo{Name: "clock", Title: "Clock", Source: "local time when the status line ran (not part of Claude Code's data)",
			Styles: []StyleInfo{{"", "24-hour"}, {"12h", "12-hour"}}},
		render: func(r *renderer, style string) rendering {
			if style == "12h" {
				return rendering{text: r.environment.Now.Format("3:04 PM")}
			}
			return rendering{text: r.environment.Now.Format("15:04")}
		},
	},
	{
		info: KindInfo{Name: "text", Title: "Custom text", Source: "the text you type",
			Absent: "Hidden while its text is empty. Press enter to type it.", Styles: single("literal text")},
		render: func(r *renderer, style string) rendering {
			return rendering{}
		},
	},
}
