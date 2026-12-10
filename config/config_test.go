package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// clearEnv unsets every LEAFNET_* override for the duration of the test.
func clearEnv(t *testing.T) {
	for _, key := range append(required, optional...) {
		t.Setenv(EnvName(key), "") // registers the restore
		os.Unsetenv(EnvName(key))
	}
}

func TestLoadFileWithEnvOverride(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
neo4j_endpoint = "db.internal"
neo4j_port = "7687"
neo4j_username = "neo4j"
neo4j_password = "from-file"
leafnet_port = "8080"
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEAFNET_NEO4J_PASSWORD", "from-env")
	t.Setenv("LEAFNET_PORT", "9090")

	if err := Load(path); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"neo4j_endpoint": "db.internal",
		"neo4j_password": "from-env",
		"leafnet_port":   "9090",
	} {
		if got := Config[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestLoadReportsMissingSettings(t *testing.T) {
	clearEnv(t)
	t.Setenv("LEAFNET_NEO4J_ENDPOINT", "localhost")

	err := Load("")
	if err == nil {
		t.Fatal("Load succeeded without required settings")
	}
	if !strings.Contains(err.Error(), "neo4j_password") || strings.Contains(err.Error(), "neo4j_endpoint") {
		t.Errorf("error %q should list exactly the missing settings", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if err := Load(filepath.Join(t.TempDir(), "nope.toml")); err == nil {
		t.Fatal("Load succeeded with a missing file")
	}
}
