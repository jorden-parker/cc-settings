package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveFixtures(t *testing.T, available map[string]string) (*httptest.Server, Endpoints) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixture, found := available[request.URL.Path]
		if !found {
			http.NotFound(writer, request)
			return
		}
		writer.Write(readFixture(t, fixture))
	}))
	t.Cleanup(server.Close)
	return server, Endpoints{
		Reference: server.URL + "/reference",
		EnvVars:   server.URL + "/env",
		Schema:    server.URL + "/schema",
		Tools:     server.URL + "/tools",
	}
}

func TestFetchDownloadsEverySource(t *testing.T) {
	server, endpoints := serveFixtures(t, map[string]string{"/reference": "reference.md", "/env": "envvars.md", "/schema": "schema.json", "/tools": "tools.md"})
	sources, warnings, err := Fetch(context.Background(), server.Client(), endpoints)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings %v", warnings)
	}
	if !strings.Contains(string(sources.Reference), "## Settings index") || !strings.Contains(string(sources.EnvVars), "## Variables") || !strings.Contains(string(sources.Schema), "thetaCount") || !strings.Contains(string(sources.Tools), "| Tool |") {
		t.Fatal("a source was not downloaded")
	}
}

func TestFetchFailsWithoutTheReference(t *testing.T) {
	server, endpoints := serveFixtures(t, map[string]string{"/env": "envvars.md", "/schema": "schema.json", "/tools": "tools.md"})
	if _, _, err := Fetch(context.Background(), server.Client(), endpoints); err == nil {
		t.Fatal("expected an error when the settings reference cannot be downloaded")
	}
}

func TestFetchFailsWithoutTheToolsReference(t *testing.T) {
	server, endpoints := serveFixtures(t, map[string]string{"/reference": "reference.md", "/env": "envvars.md", "/schema": "schema.json"})
	_, _, err := Fetch(context.Background(), server.Client(), endpoints)
	if err == nil || !strings.Contains(err.Error(), "tools reference") {
		t.Fatalf("expected an error that names the tools reference, got %v", err)
	}
}

func TestFetchWarnsAboutMissingOptionalSources(t *testing.T) {
	server, endpoints := serveFixtures(t, map[string]string{"/reference": "reference.md", "/tools": "tools.md"})
	sources, warnings, err := Fetch(context.Background(), server.Client(), endpoints)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Fatalf("expected two warnings, got %v", warnings)
	}
	if len(sources.EnvVars) != 0 || len(sources.Schema) != 0 {
		t.Fatal("failed downloads must leave their source empty")
	}
}
