package lanternprocessor

import (
	"errors"
	"strings"
	"time"
)

// Config is the lantern processor's configuration.
//
// Default values are placeholders to tune in M4, not measured numbers.
type Config struct {
	// AgentEndpoint is the agent base URL; "{node}" is replaced by the
	// span's k8s.node.name, e.g. "http://{node}:9464".
	AgentEndpoint string `mapstructure:"agent_endpoint"`
	// AgentEndpoints maps a node name to a fixed base URL. Wins over
	// AgentEndpoint. Used for tests and for nodes that need an override.
	AgentEndpoints map[string]string `mapstructure:"agent_endpoints"`
	// Timeout bounds one agent query (DESIGN.md section 9).
	Timeout time.Duration `mapstructure:"timeout"`
	// SlowThreshold: only spans at least this long get a verdict.
	SlowThreshold time.Duration `mapstructure:"slow_threshold"`
	// WindowPadding widens the query window on both sides for clock skew.
	WindowPadding time.Duration `mapstructure:"window_padding"`
	// MaxConcurrency caps agent queries in flight per batch.
	MaxConcurrency int `mapstructure:"max_concurrency"`
	// SpanEvents adds one span event per evidence list item.
	SpanEvents bool `mapstructure:"span_events"`
}

func createDefaultConfig() *Config {
	return &Config{
		AgentEndpoint:  "http://{node}:9464",
		Timeout:        250 * time.Millisecond,
		SlowThreshold:  100 * time.Millisecond,
		WindowPadding:  50 * time.Millisecond,
		MaxConcurrency: 16,
		SpanEvents:     true,
	}
}

// Validate checks the configuration.
func (c *Config) Validate() error {
	var errs []error
	if c.AgentEndpoint == "" && len(c.AgentEndpoints) == 0 {
		errs = append(errs, errors.New("agent_endpoint or agent_endpoints must be set"))
	}
	if c.AgentEndpoint != "" && !strings.Contains(c.AgentEndpoint, "{node}") {
		errs = append(errs, errors.New(`agent_endpoint must contain "{node}"`))
	}
	if c.Timeout <= 0 {
		errs = append(errs, errors.New("timeout must be positive"))
	}
	if c.SlowThreshold < 0 {
		errs = append(errs, errors.New("slow_threshold must not be negative"))
	}
	if c.WindowPadding < 0 {
		errs = append(errs, errors.New("window_padding must not be negative"))
	}
	if c.MaxConcurrency <= 0 {
		errs = append(errs, errors.New("max_concurrency must be positive"))
	}
	return errors.Join(errs...)
}
