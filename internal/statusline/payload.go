package statusline

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

type Payload struct {
	Cwd            string `json:"cwd"`
	SessionID      string `json:"session_id"`
	SessionName    string `json:"session_name,omitempty"`
	PromptID       string `json:"prompt_id,omitempty"`
	TranscriptPath string `json:"transcript_path"`
	Version        string `json:"version"`
	Model          struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Workspace struct {
		CurrentDir  string      `json:"current_dir"`
		ProjectDir  string      `json:"project_dir"`
		AddedDirs   []string    `json:"added_dirs"`
		GitWorktree string      `json:"git_worktree,omitempty"`
		Repo        *Repository `json:"repo,omitempty"`
	} `json:"workspace"`
	OutputStyle struct {
		Name string `json:"name"`
	} `json:"output_style"`
	Cost struct {
		TotalCostUSD       *float64 `json:"total_cost_usd"`
		TotalDurationMS    *float64 `json:"total_duration_ms"`
		TotalAPIDurationMS *float64 `json:"total_api_duration_ms"`
		TotalLinesAdded    *int64   `json:"total_lines_added"`
		TotalLinesRemoved  *int64   `json:"total_lines_removed"`
	} `json:"cost"`
	ContextWindow struct {
		TotalInputTokens    *int64        `json:"total_input_tokens"`
		TotalOutputTokens   *int64        `json:"total_output_tokens"`
		ContextWindowSize   *int64        `json:"context_window_size"`
		UsedPercentage      *float64      `json:"used_percentage"`
		RemainingPercentage *float64      `json:"remaining_percentage"`
		CurrentUsage        *CurrentUsage `json:"current_usage"`
	} `json:"context_window"`
	Exceeds200KTokens bool         `json:"exceeds_200k_tokens"`
	PromptCache       *PromptCache `json:"prompt_cache,omitempty"`
	FastMode          bool         `json:"fast_mode"`
	Effort            *struct {
		Level string `json:"level"`
	} `json:"effort,omitempty"`
	Thinking *struct {
		Enabled bool `json:"enabled"`
	} `json:"thinking,omitempty"`
	RateLimits *RateLimits `json:"rate_limits,omitempty"`
	Vim        *struct {
		Mode string `json:"mode"`
	} `json:"vim,omitempty"`
	Agent *struct {
		Name string `json:"name"`
	} `json:"agent,omitempty"`
	PR       *PullRequest `json:"pr,omitempty"`
	Worktree *Worktree    `json:"worktree,omitempty"`
}

type Repository struct {
	Host  string `json:"host"`
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

type CurrentUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
}

type PromptCache struct {
	Warm                bool             `json:"warm"`
	CachingObserved     bool             `json:"caching_observed"`
	TTL                 string           `json:"ttl"`
	ExpiresAt           *int64           `json:"expires_at"`
	Requests            int64            `json:"requests"`
	Misses              int64            `json:"misses"`
	ExpectedRebuilds    int64            `json:"expected_rebuilds"`
	HitRatio            *float64         `json:"hit_ratio"`
	CacheWriteTokens    int64            `json:"cache_write_tokens"`
	MissRecacheTokens   int64            `json:"miss_recache_tokens"`
	LastMissAt          *int64           `json:"last_miss_at"`
	LastMissCause       *MissCause       `json:"last_miss_cause"`
	MissCauses          map[string]int64 `json:"miss_causes"`
	RecacheTokensIfCold *int64           `json:"recache_tokens_if_cold"`
}

type MissCause struct {
	Causes          []string `json:"causes"`
	ToolsAdded      *int64   `json:"tools_added,omitempty"`
	ToolsRemoved    *int64   `json:"tools_removed,omitempty"`
	SystemCharDelta *int64   `json:"system_char_delta,omitempty"`
}

type RateLimits struct {
	FiveHour   *RateWindow `json:"five_hour,omitempty"`
	SevenDay   *RateWindow `json:"seven_day,omitempty"`
	SpendLimit *SpendLimit `json:"spend_limit,omitempty"`
}

type RateWindow struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

type SpendLimit struct {
	UsedPercentage float64  `json:"used_percentage"`
	ResetsAt       int64    `json:"resets_at"`
	UsedUSD        *float64 `json:"used_usd,omitempty"`
	LimitUSD       *float64 `json:"limit_usd,omitempty"`
	Period         string   `json:"period,omitempty"`
}

type PullRequest struct {
	Number      int64  `json:"number"`
	URL         string `json:"url"`
	ReviewState string `json:"review_state,omitempty"`
	Kind        string `json:"kind,omitempty"`
}

type Worktree struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Branch         string `json:"branch,omitempty"`
	OriginalCwd    string `json:"original_cwd"`
	OriginalBranch string `json:"original_branch,omitempty"`
}

func ParsePayload(data []byte) (Payload, error) {
	var payload Payload
	if err := json.Unmarshal(data, &payload); err != nil {
		return Payload{}, fmt.Errorf("status line input is not the JSON Claude Code sends: %w", err)
	}
	return payload, nil
}

func (p Payload) ClaudeConfigDirectory() string {
	projectsDirectory := filepath.Dir(filepath.Dir(p.TranscriptPath))
	if filepath.Base(projectsDirectory) != "projects" {
		return ""
	}
	return filepath.Dir(projectsDirectory)
}

func (p Payload) currentDirectory() string {
	if p.Workspace.CurrentDir != "" {
		return p.Workspace.CurrentDir
	}
	return p.Cwd
}

func (p Payload) BeforeFirstResponse() bool {
	window := p.ContextWindow
	nothingInContext := window.TotalInputTokens == nil || *window.TotalInputTokens == 0
	return window.CurrentUsage == nil && p.PromptCache == nil && nothingInContext
}
