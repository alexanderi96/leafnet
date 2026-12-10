// Package config loads leafnet's settings from an optional TOML file and
// from LEAFNET_* environment variables, which take precedence.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config holds the loaded settings, keyed by their TOML name.
var Config map[string]string

// required lists the settings the application cannot start without.
var required = []string{
	"neo4j_endpoint",
	"neo4j_port",
	"neo4j_username",
	"neo4j_password",
	"leafnet_port",
}

// optional lists the settings that may be omitted.
var optional = []string{
	"neo4j_database", // defaults to the server's default database
	"cookie_secure",  // "false" allows the session cookie over plain HTTP
}

// Load reads the TOML file at path (skipped when path is empty), applies
// environment overrides and checks that every required setting is present.
func Load(path string) error {
	Config = make(map[string]string)

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := toml.Unmarshal(data, &Config); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
	}

	for _, key := range append(required, optional...) {
		if v, ok := os.LookupEnv(EnvName(key)); ok {
			Config[key] = v
		}
	}

	var missing []string
	for _, key := range required {
		if Config[key] == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing settings: %s", strings.Join(missing, ", "))
	}
	return nil
}

// EnvName returns the environment variable that overrides a setting,
// e.g. neo4j_port -> LEAFNET_NEO4J_PORT, leafnet_port -> LEAFNET_PORT.
func EnvName(key string) string {
	return "LEAFNET_" + strings.ToUpper(strings.TrimPrefix(key, "leafnet_"))
}
