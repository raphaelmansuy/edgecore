package controller

import (
	"testing"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestFindCLIToolReturnsMatchingDefinition(t *testing.T) {
	tool, err := findCLITool([]edgev1.CLIToolDefinition{
		{Name: "git_clone", Runtime: edgev1.CLIToolRuntimeShell},
		{Name: "weather_api", Runtime: edgev1.CLIToolRuntimeOpenAPI},
	}, "weather_api")
	if err != nil {
		t.Fatalf("findCLITool returned error: %v", err)
	}
	if tool.Runtime != edgev1.CLIToolRuntimeOpenAPI {
		t.Fatalf("runtime = %q, want openapi", tool.Runtime)
	}
}

func TestDefaultRegistryNamespaceFallsBackToPlatformNamespace(t *testing.T) {
	if got := defaultRegistryNamespace(""); got != "edgecore-system" {
		t.Fatalf("default registry namespace = %q, want edgecore-system", got)
	}
}
