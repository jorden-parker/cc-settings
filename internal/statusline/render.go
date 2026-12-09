package statusline

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type GitStatus struct {
	Branch    string
	Staged    int
	Modified  int
	Untracked int
}

type Environment struct {
	Now      time.Time
	Home     string
	Git      func(directory string) (GitStatus, bool)
	MaxWidth int
}

type StyleInfo struct {
	Name  string
	Title string
}

type KindInfo struct {
	Name      string
	Title     string
	Source    string
	Styles    []StyleInfo
	AutoColor bool
}

var ColorNames = []string{"", "auto", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "gray"}

var colorCodes = map[string]string{
	"red": "31", "green": "32", "yellow": "33", "blue": "34",
	"magenta": "35", "cyan": "36", "white": "37", "gray": "90",
}

const barWidth = 10

type rendering struct {
	text      string
	autoColor string
	link      string
}

type renderer struct {
	payload     Payload
	environment Environment
	git         GitStatus
	gitFound    bool
	gitQueried  bool
}

type kindDefinition struct {
	info   KindInfo
	render func(*renderer, string) rendering
}

func Kinds() []KindInfo {
	infos := make([]KindInfo, len(kindDefinitions))
	for index, definition := range kindDefinitions {
		infos[index] = definition.info
	}
	return infos
}

func KindNamed(name string) (KindInfo, bool) {
	for _, definition := range kindDefinitions {
		if definition.info.Name == name {
			return definition.info, true
		}
	}
	return KindInfo{}, false
}

func single(title string) []StyleInfo {
	return []StyleInfo{{Name: "", Title: title}}
}

func thresholdColor(percentage float64) string {
	switch {
	case percentage >= 90:
		return "red"
	case percentage >= 70:
		return "yellow"
	}
	return "green"
}

func bar(percentage float64) string {
	filled := int(math.Round(percentage / 100 * barWidth))
	filled = max(0, min(barWidth, filled))
	return strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
}

func percentText(percentage float64) string {
	return strconv.Itoa(int(math.Round(percentage))) + "%"
}

func formatTokens(tokens int64) string {
	switch {
	case tokens >= 1_000_000:
		return trimTrailingZero(fmt.Sprintf("%.1f", float64(tokens)/1_000_000)) + "M"
	case tokens >= 1_000:
		return trimTrailingZero(fmt.Sprintf("%.1f", float64(tokens)/1_000)) + "k"
	}
	return strconv.FormatInt(tokens, 10)
}

func trimTrailingZero(number string) string {
	return strings.TrimSuffix(number, ".0")
}

func formatDuration(duration time.Duration) string {
	seconds := int64(duration / time.Second)
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm%02ds", seconds/60, seconds%60)
	case seconds < 86400:
		return fmt.Sprintf("%dh%02dm", seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%dd%02dh", seconds/86400, seconds%86400/3600)
}

func (r *renderer) gitStatus() (GitStatus, bool) {
	if !r.gitQueried {
		r.gitQueried = true
		if r.environment.Git != nil {
			r.git, r.gitFound = r.environment.Git(r.payload.currentDirectory())
		}
	}
	return r.git, r.gitFound
}

func (r *renderer) rateWindow(label string, window *RateWindow, style string) rendering {
	if window == nil || window.ResetsAt < r.environment.Now.Unix() {
		return rendering{}
	}
	text := label + " " + percentText(window.UsedPercentage)
	switch style {
	case "reset":
		text += " ↻" + formatDuration(time.Unix(window.ResetsAt, 0).Sub(r.environment.Now))
	case "bar":
		text = label + " " + bar(window.UsedPercentage) + " " + percentText(window.UsedPercentage)
	}
	return rendering{text: text, autoColor: thresholdColor(window.UsedPercentage)}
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
		info: KindInfo{Name: "directory", Title: "Directory", Source: "workspace.current_dir, workspace.project_dir",
			Styles: []StyleInfo{{"", "current folder name"}, {"path", "full path, ~ for home"}, {"project", "project folder name"}}},
		render: func(r *renderer, style string) rendering {
			current := r.payload.currentDirectory()
			if current == "" {
				return rendering{}
			}
			switch style {
			case "path":
				home := r.environment.Home
				if home != "" && (current == home || strings.HasPrefix(current, home+string(filepath.Separator))) {
					return rendering{text: "~" + current[len(home):]}
				}
				return rendering{text: current}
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
		info: KindInfo{Name: "repo", Title: "Repository", Source: "workspace.repo (absent without an origin remote)",
			Styles: []StyleInfo{{"", "owner/name"}, {"name", "name"}}},
		render: func(r *renderer, style string) rendering {
			repository := r.payload.Workspace.Repo
			if repository == nil || repository.Name == "" {
				return rendering{}
			}
			if style == "name" || repository.Owner == "" {
				return rendering{text: repository.Name}
			}
			return rendering{text: repository.Owner + "/" + repository.Name}
		},
	},
	{
		info: KindInfo{Name: "context", Title: "Context window", AutoColor: true,
			Source: "context_window.used_percentage (share of the auto-compact window; null early in a session), total_input_tokens, context_window_size",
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
			case "remaining":
				if window.RemainingPercentage == nil {
					return rendering{}
				}
				return rendering{text: percentText(*window.RemainingPercentage) + " left", autoColor: thresholdColor(100 - *window.RemainingPercentage)}
			}
			if window.UsedPercentage == nil {
				return rendering{}
			}
			used := *window.UsedPercentage
			if style == "percent" {
				return rendering{text: percentText(used), autoColor: thresholdColor(used)}
			}
			return rendering{text: bar(used) + " " + percentText(used), autoColor: thresholdColor(used)}
		},
	},
	{
		info: KindInfo{Name: "cost", Title: "Session cost", Source: "cost.total_cost_usd (client-side estimate at list price)", Styles: single("US dollars")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Cost.TotalCostUSD == nil {
				return rendering{}
			}
			return rendering{text: fmt.Sprintf("$%.2f", *r.payload.Cost.TotalCostUSD)}
		},
	},
	{
		info: KindInfo{Name: "duration", Title: "Duration", Source: "cost.total_duration_ms, cost.total_api_duration_ms",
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
		info: KindInfo{Name: "lines", Title: "Lines changed", Source: "cost.total_lines_added, cost.total_lines_removed", Styles: single("+added -removed")},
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
			Source: "rate_limits.five_hour (claude.ai subscribers, after the first response)",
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
			Source: "rate_limits.seven_day (claude.ai subscribers, after the first response)",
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
			Source: "rate_limits.spend_limit (only behind a Claude apps gateway with spend limits)",
			Styles: []StyleInfo{{"", "percent used"}, {"usd", "dollars used / limit"}}},
		render: func(r *renderer, style string) rendering {
			if r.payload.RateLimits == nil || r.payload.RateLimits.SpendLimit == nil {
				return rendering{}
			}
			limit := r.payload.RateLimits.SpendLimit
			if limit.ResetsAt < r.environment.Now.Unix() {
				return rendering{}
			}
			color := thresholdColor(limit.UsedPercentage)
			if style == "usd" && limit.UsedUSD != nil && limit.LimitUSD != nil {
				return rendering{text: fmt.Sprintf("$%.2f/$%.2f", *limit.UsedUSD, *limit.LimitUSD), autoColor: color}
			}
			return rendering{text: "spend " + percentText(limit.UsedPercentage), autoColor: color}
		},
	},
	{
		info: KindInfo{Name: "cache", Title: "Prompt cache", AutoColor: true,
			Source: "prompt_cache.warm, prompt_cache.hit_ratio (after the first response)",
			Styles: []StyleInfo{{"", "warm or cold"}, {"hit", "hit ratio"}, {"both", "state and hit ratio"}}},
		render: func(r *renderer, style string) rendering {
			cache := r.payload.PromptCache
			if cache == nil {
				return rendering{}
			}
			state, color := "cold", "yellow"
			if cache.Warm {
				state, color = "warm", "green"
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
			}
			return rendering{text: "cache " + state, autoColor: color}
		},
	},
	{
		info: KindInfo{Name: "effort", Title: "Effort level", Source: "effort.level (absent when the model has no effort parameter)", Styles: single("level")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Effort == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Effort.Level}
		},
	},
	{
		info: KindInfo{Name: "thinking", Title: "Thinking", Source: "thinking.enabled (shown only while on)", Styles: single("shown while on")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Thinking == nil || !r.payload.Thinking.Enabled {
				return rendering{}
			}
			return rendering{text: "thinking"}
		},
	},
	{
		info: KindInfo{Name: "fast", Title: "Fast mode", Source: "fast_mode (shown only while on)", Styles: single("shown while on")},
		render: func(r *renderer, style string) rendering {
			if !r.payload.FastMode {
				return rendering{}
			}
			return rendering{text: "fast"}
		},
	},
	{
		info: KindInfo{Name: "session", Title: "Session", Source: "session_name (absent until named or titled), session_id",
			Styles: []StyleInfo{{"", "session name"}, {"id", "first 8 characters of the ID"}}},
		render: func(r *renderer, style string) rendering {
			if style == "id" {
				identifier := r.payload.SessionID
				if len(identifier) > 8 {
					identifier = identifier[:8]
				}
				return rendering{text: identifier}
			}
			return rendering{text: r.payload.SessionName}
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
		info: KindInfo{Name: "vim", Title: "Vim mode", Source: "vim.mode (only with vim mode enabled)", Styles: single("mode")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Vim == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Vim.Mode}
		},
	},
	{
		info: KindInfo{Name: "agent", Title: "Agent", Source: "agent.name (only with --agent or an agent setting)", Styles: single("name")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Agent == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Agent.Name}
		},
	},
	{
		info: KindInfo{Name: "pr", Title: "Pull request", AutoColor: true,
			Source: "pr.number, pr.review_state, pr.url (only while the branch has an open PR)",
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
				text += " " + strings.ReplaceAll(pullRequest.ReviewState, "_", " ")
			}
			color := map[string]string{"approved": "green", "pending": "yellow", "changes_requested": "red", "draft": "gray"}[pullRequest.ReviewState]
			return rendering{text: text, autoColor: color, link: pullRequest.URL}
		},
	},
	{
		info: KindInfo{Name: "worktree", Title: "Worktree", Source: "worktree.name (only in a worktree session)", Styles: single("name")},
		render: func(r *renderer, style string) rendering {
			if r.payload.Worktree == nil {
				return rendering{}
			}
			return rendering{text: r.payload.Worktree.Name}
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
		info: KindInfo{Name: "text", Title: "Custom text", Source: "the text you type", Styles: single("literal text")},
		render: func(r *renderer, style string) rendering {
			return rendering{}
		},
	},
}

func paint(segment Segment, rendered rendering) string {
	text := segment.Prefix + rendered.text
	color := segment.Color
	if color == "auto" {
		color = rendered.autoColor
	}
	var codes []string
	if segment.Bold {
		codes = append(codes, "1")
	}
	if code, known := colorCodes[color]; known {
		codes = append(codes, code)
	}
	if len(codes) > 0 {
		text = "\x1b[" + strings.Join(codes, ";") + "m" + text + "\x1b[0m"
	}
	if rendered.link != "" {
		text = "\x1b]8;;" + rendered.link + "\x07" + text + "\x1b]8;;\x07"
	}
	return text
}

func (r *renderer) segment(segment Segment) string {
	if segment.Kind == "text" {
		if segment.Text == "" {
			return ""
		}
		return paint(segment, rendering{text: segment.Text})
	}
	for _, definition := range kindDefinitions {
		if definition.info.Name != segment.Kind {
			continue
		}
		rendered := definition.render(r, segment.Style)
		if rendered.text == "" {
			return ""
		}
		return paint(segment, rendered)
	}
	return ""
}

func RenderSegment(segment Segment, payload Payload, environment Environment) string {
	return (&renderer{payload: payload, environment: environment}).segment(segment)
}

func Render(config Config, payload Payload, environment Environment) string {
	active := &renderer{payload: payload, environment: environment}
	separator := config.Separator
	if separator == "" {
		separator = DefaultSeparator
	}
	styledSeparator := "\x1b[90m" + separator + "\x1b[0m"
	var lines []string
	for _, line := range config.Lines {
		var parts []string
		for _, segment := range line {
			if rendered := active.segment(segment); rendered != "" {
				parts = append(parts, rendered)
			}
		}
		if environment.MaxWidth > 0 {
			for len(parts) > 1 && ansi.StringWidth(strings.Join(parts, separator)) > environment.MaxWidth {
				parts = parts[:len(parts)-1]
			}
		}
		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, styledSeparator))
		}
	}
	return strings.Join(lines, "\n")
}

func MaxWidthFromColumns(columns string, padding int) int {
	width, err := strconv.Atoi(strings.TrimSpace(columns))
	if err != nil {
		return 0
	}
	return max(0, width-4-2*padding)
}

func StripControlSequences(text string) string {
	return ansi.Strip(text)
}

func DisplayWidth(text string) int {
	return ansi.StringWidth(text)
}
