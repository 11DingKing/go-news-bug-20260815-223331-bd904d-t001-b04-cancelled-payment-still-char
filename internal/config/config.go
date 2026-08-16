package config

import (
	"fmt"
	"os"
)

// DefaultPort is the fixed service port assigned to this project.
const DefaultPort = 58272

// Config holds runtime configuration for the fulfillment service.
type Config struct {
	Port            int
	ShutdownTimeout int
	QueueWorkers    int
	MaxRetries      int
}

// Default returns the default configuration, using the assigned port 58272.
func Default() Config {
	return Config{
		Port:            DefaultPort,
		ShutdownTimeout: 5,
		QueueWorkers:    4,
		MaxRetries:      3,
	}
}

// Load reads configuration from the environment, falling back to defaults.
func Load() Config {
	cfg := Default()
	if v := os.Getenv("FULFILLMENT_PORT"); v != "" {
		var p int
		if _, err := fmt.Sscanf(v, "%d", &p); err == nil && p > 0 {
			cfg.Port = p
		}
	}
	return cfg
}

// Address returns the listen address for the configured port.
func (c Config) Address() string {
	return fmt.Sprintf(":%d", c.Port)
}
