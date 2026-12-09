package catalog

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

type Endpoints struct {
	Reference string
	EnvVars   string
	Schema    string
	Tools     string
}

var DefaultEndpoints = Endpoints{
	Reference: "https://code.claude.com/docs/en/settings-reference.md",
	EnvVars:   "https://code.claude.com/docs/en/env-vars.md",
	Schema:    "https://json.schemastore.org/claude-code-settings.json",
	Tools:     ToolsDocsURL + ".md",
}

const largestAcceptedDownload = 16 << 20

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "cc-settings")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, response.Status)
	}
	return io.ReadAll(io.LimitReader(response.Body, largestAcceptedDownload))
}

func Fetch(ctx context.Context, client *http.Client, endpoints Endpoints) (Sources, []string, error) {
	reference, err := download(ctx, client, endpoints.Reference)
	if err != nil {
		return Sources{}, nil, fmt.Errorf("settings reference: %w", err)
	}
	tools, err := download(ctx, client, endpoints.Tools)
	if err != nil {
		return Sources{}, nil, fmt.Errorf("tools reference: %w", err)
	}
	sources := Sources{Reference: reference, Tools: tools}
	var warnings []string
	if sources.EnvVars, err = download(ctx, client, endpoints.EnvVars); err != nil {
		sources.EnvVars = nil
		warnings = append(warnings, fmt.Sprintf("environment variables skipped: %v", err))
	}
	if sources.Schema, err = download(ctx, client, endpoints.Schema); err != nil {
		sources.Schema = nil
		warnings = append(warnings, fmt.Sprintf("settings schema skipped: %v", err))
	}
	return sources, warnings, nil
}
