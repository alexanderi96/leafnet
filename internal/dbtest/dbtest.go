// Package dbtest configures integration tests to use a real Neo4j instance.
package dbtest

import (
	"os"

	"github.com/alexanderi96/leafnet/config"
)

// Configure loads the configuration from the LEAFNET_NEO4J_* environment
// variables; the caller then runs db.Init. It returns false when no database
// is configured, so callers can skip their integration tests.
func Configure() (bool, error) {
	if os.Getenv("LEAFNET_NEO4J_ENDPOINT") == "" {
		return false, nil
	}
	if os.Getenv("LEAFNET_PORT") == "" {
		os.Setenv("LEAFNET_PORT", "0") // not used by tests, but required by config
	}
	if err := config.Load(""); err != nil {
		return false, err
	}
	return true, nil
}
