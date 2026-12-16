package imagevariant

import (
	"strings"
	"testing"
)

func TestMissingAIRuntime(t *testing.T) {
	t.Setenv(EnvVar, "")
	if err := MissingAIRuntime("Camie"); err != nil {
		t.Fatalf("outside Docker: %v", err)
	}
	t.Setenv(EnvVar, "full")
	if err := MissingAIRuntime("Camie"); err != nil {
		t.Fatalf("full image: %v", err)
	}
	t.Setenv(EnvVar, "slim")
	err := MissingAIRuntime("Camie tagging")
	if err == nil || !strings.Contains(err.Error(), "Camie tagging") || !strings.Contains(err.Error(), "-full") {
		t.Fatalf("slim image: %v", err)
	}
}
