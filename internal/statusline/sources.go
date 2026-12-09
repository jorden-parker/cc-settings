package statusline

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func Capture(path string, raw []byte) error {
	return writeFileAtomically(path, raw)
}

func LoadCaptured(path string) (Payload, time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Payload{}, time.Time{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Payload{}, time.Time{}, err
	}
	payload, err := ParsePayload(data)
	if err != nil {
		return Payload{}, time.Time{}, err
	}
	return payload, info.ModTime(), nil
}

type transcriptRecord struct {
	Type        string `json:"type"`
	Cwd         string `json:"cwd"`
	SessionID   string `json:"sessionId"`
	Version     string `json:"version"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		Model string        `json:"model"`
		Usage *CurrentUsage `json:"usage"`
	} `json:"message"`
}

func PayloadFromTranscript(path string) (Payload, error) {
	file, err := os.Open(path)
	if err != nil {
		return Payload{}, err
	}
	defer file.Close()
	payload := Payload{TranscriptPath: path}
	var latestUsage *CurrentUsage
	reader := bufio.NewReaderSize(file, 1<<20)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var record transcriptRecord
			if json.Unmarshal(line, &record) == nil && !record.IsSidechain {
				if record.SessionID != "" {
					payload.SessionID = record.SessionID
				}
				if record.Version != "" {
					payload.Version = record.Version
				}
				if record.Cwd != "" {
					if payload.Workspace.ProjectDir == "" {
						payload.Workspace.ProjectDir = record.Cwd
					}
					payload.Workspace.CurrentDir = record.Cwd
					payload.Cwd = record.Cwd
				}
				isModelResponse := record.Type == "assistant" && record.Message.Usage != nil && record.Message.Model != "" && !strings.HasPrefix(record.Message.Model, "<")
				if isModelResponse {
					payload.Model.ID = record.Message.Model
					latestUsage = record.Message.Usage
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return Payload{}, readErr
		}
	}
	if payload.SessionID == "" && payload.Model.ID == "" {
		return Payload{}, errors.New("the transcript holds no session records")
	}
	if latestUsage != nil {
		totalInput := latestUsage.InputTokens + latestUsage.CacheCreationInputTokens + latestUsage.CacheReadInputTokens
		totalOutput := latestUsage.OutputTokens
		payload.ContextWindow.TotalInputTokens = &totalInput
		payload.ContextWindow.TotalOutputTokens = &totalOutput
		payload.ContextWindow.CurrentUsage = latestUsage
	}
	return payload, nil
}

func NewestTranscript(projectsDirectory string) string {
	candidates, _ := filepath.Glob(filepath.Join(projectsDirectory, "*", "*.jsonl"))
	newest := ""
	var newestTime time.Time
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestTime) {
			newest, newestTime = candidate, info.ModTime()
		}
	}
	return newest
}

func ExamplePayload(now time.Time) Payload {
	number := func(value float64) *float64 { return &value }
	count := func(value int64) *int64 { return &value }
	var payload Payload
	payload.Cwd = "/home/you/code/example-app/api"
	payload.SessionID = "3f2a9c1e-0000-4000-8000-example00000"
	payload.SessionName = "example-session"
	payload.PromptID = "550e8400-e29b-41d4-a716-446655440000"
	payload.TranscriptPath = "/home/you/.claude/projects/example-app/3f2a9c1e.jsonl"
	payload.Version = "2.1.340"
	payload.Model.ID = "claude-opus-5-5"
	payload.Model.DisplayName = "Opus 5.5"
	payload.Workspace.CurrentDir = payload.Cwd
	payload.Workspace.ProjectDir = "/home/you/code/example-app"
	payload.Workspace.AddedDirs = []string{"/home/you/code/shared-lib"}
	payload.Workspace.GitWorktree = "feature-x"
	payload.Workspace.Repo = &Repository{Host: "github.com", Owner: "example-org", Name: "example-app"}
	payload.OutputStyle.Name = "Explanatory"
	payload.Cost.TotalCostUSD = number(2.47)
	payload.Cost.TotalDurationMS = number(5_400_000)
	payload.Cost.TotalAPIDurationMS = number(610_000)
	payload.Cost.TotalLinesAdded = count(212)
	payload.Cost.TotalLinesRemoved = count(48)
	payload.ContextWindow.TotalInputTokens = count(760_000)
	payload.ContextWindow.TotalOutputTokens = count(1_900)
	payload.ContextWindow.ContextWindowSize = count(1_000_000)
	payload.ContextWindow.UsedPercentage = number(76)
	payload.ContextWindow.RemainingPercentage = number(24)
	payload.ContextWindow.CurrentUsage = &CurrentUsage{InputTokens: 9_000, OutputTokens: 1_900, CacheCreationInputTokens: 4_000, CacheReadInputTokens: 747_000}
	payload.Exceeds200KTokens = true
	payload.PromptCache = &PromptCache{
		Warm: true, CachingObserved: true, TTL: "1h", ExpiresAt: count(now.Add(40 * time.Minute).Unix()),
		Requests: 31, Misses: 2, ExpectedRebuilds: 1, HitRatio: number(0.88),
		CacheWriteTokens: 352_000, MissRecacheTokens: 61_000,
		LastMissAt:          count(now.Add(-12 * time.Minute).Unix()),
		LastMissCause:       &MissCause{Causes: []string{"tools_changed"}, ToolsAdded: count(2), ToolsRemoved: count(0)},
		MissCauses:          map[string]int64{"tools_changed": 2},
		RecacheTokensIfCold: count(760_000),
	}
	payload.FastMode = true
	payload.Effort = &struct {
		Level string `json:"level"`
	}{Level: "high"}
	payload.Thinking = &struct {
		Enabled bool `json:"enabled"`
	}{Enabled: true}
	payload.RateLimits = &RateLimits{
		FiveHour:   &RateWindow{UsedPercentage: 37, ResetsAt: now.Add(133 * time.Minute).Unix()},
		SevenDay:   &RateWindow{UsedPercentage: 62, ResetsAt: now.Add(76 * time.Hour).Unix()},
		SpendLimit: &SpendLimit{UsedPercentage: 45, ResetsAt: now.Add(12 * 24 * time.Hour).Unix(), UsedUSD: number(225), LimitUSD: number(500), Period: "monthly"},
	}
	payload.Vim = &struct {
		Mode string `json:"mode"`
	}{Mode: "NORMAL"}
	payload.Agent = &struct {
		Name string `json:"name"`
	}{Name: "reviewer"}
	payload.PR = &PullRequest{Number: 128, URL: "https://github.com/example-org/example-app/pull/128", ReviewState: "pending"}
	payload.Worktree = &Worktree{Name: "feature-x", Path: "/home/you/code/example-app/.claude/worktrees/feature-x", Branch: "worktree-feature-x", OriginalCwd: "/home/you/code/example-app", OriginalBranch: "main"}
	return payload
}

func parseGitStatus(output string) GitStatus {
	var status GitStatus
	commit := ""
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			commit = strings.TrimPrefix(line, "# branch.oid ")
		case strings.HasPrefix(line, "# branch.head "):
			status.Branch = strings.TrimPrefix(line, "# branch.head ")
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "):
			if len(line) < 4 {
				continue
			}
			if line[2] != '.' {
				status.Staged++
			}
			if line[3] != '.' {
				status.Modified++
			}
		case strings.HasPrefix(line, "u "):
			status.Modified++
		case strings.HasPrefix(line, "? "):
			status.Untracked++
		}
	}
	if status.Branch == "(detached)" {
		status.Branch = commit
		if len(status.Branch) > 7 {
			status.Branch = status.Branch[:7]
		}
	}
	return status
}

func QueryGit(directory string) (GitStatus, bool) {
	if directory == "" {
		return GitStatus{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", directory, "status", "--porcelain=v2", "--branch")
	output, err := command.Output()
	if err != nil {
		return GitStatus{}, false
	}
	return parseGitStatus(string(output)), true
}

func PonytailIn(fallbackConfigDirectory string) func(claudeConfigDirectory, projectDirectory string) (level string, isInstalled bool) {
	return func(configDirectory, projectDirectory string) (string, bool) {
		if configDirectory == "" {
			configDirectory = fallbackConfigDirectory
		}
		listed, err := os.ReadFile(filepath.Join(configDirectory, "plugins", "installed_plugins.json"))
		if err != nil {
			return "", false
		}
		var installed struct {
			Plugins map[string]json.RawMessage `json:"plugins"`
		}
		if json.Unmarshal(listed, &installed) != nil {
			return "", false
		}
		isInstalled := false
		for pluginID := range installed.Plugins {
			isInstalled = isInstalled || strings.HasPrefix(pluginID, "ponytail@")
		}
		if !isInstalled {
			return "", false
		}
		levelFile := filepath.Join(configDirectory, ".ponytail-active")
		if projectDirectory != "" {
			levelFile = filepath.Join(configDirectory, "ponytail-modes", fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Clean(projectDirectory)))))
		}
		level, _ := os.ReadFile(levelFile)
		return strings.TrimSpace(string(level)), true
	}
}

func ModifiedTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
