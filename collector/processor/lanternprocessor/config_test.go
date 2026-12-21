package lanternprocessor

import (
	"path/filepath"
	"testing"
	"time"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/confmap/confmaptest"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := NewFactory().CreateDefaultConfig().(*Config)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
}

func TestLoadConfig(t *testing.T) {
	cm, err := confmaptest.LoadConf(filepath.Join("testdata", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id   component.ID
		want *Config
	}{
		{id: component.NewID(componentType), want: createDefaultConfig()},
		{
			id: component.NewIDWithName(componentType, "custom"),
			want: &Config{
				AgentEndpoint:  "http://{node}.agents.lantern.svc:9464",
				AgentEndpoints: map[string]string{"kind-worker": "http://127.0.0.1:9464"},
				Timeout:        100 * time.Millisecond,
				SlowThreshold:  250 * time.Millisecond,
				WindowPadding:  20 * time.Millisecond,
				MaxConcurrency: 4,
				SpanEvents:     false,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.id.String(), func(t *testing.T) {
			sub, err := cm.Sub(tt.id.String())
			if err != nil {
				t.Fatal(err)
			}
			cfg := NewFactory().CreateDefaultConfig().(*Config)
			if err := sub.Unmarshal(cfg); err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatal(err)
			}
			if cfg.AgentEndpoint != tt.want.AgentEndpoint || cfg.Timeout != tt.want.Timeout ||
				cfg.SlowThreshold != tt.want.SlowThreshold || cfg.WindowPadding != tt.want.WindowPadding ||
				cfg.MaxConcurrency != tt.want.MaxConcurrency || cfg.SpanEvents != tt.want.SpanEvents ||
				len(cfg.AgentEndpoints) != len(tt.want.AgentEndpoints) {
				t.Fatalf("got %+v, want %+v", cfg, tt.want)
			}
		})
	}
}

func TestValidateRejects(t *testing.T) {
	bad := []func(*Config){
		func(c *Config) { c.AgentEndpoint = ""; c.AgentEndpoints = nil },
		func(c *Config) { c.AgentEndpoint = "http://agent:9464" },
		func(c *Config) { c.Timeout = 0 },
		func(c *Config) { c.SlowThreshold = -time.Second },
		func(c *Config) { c.WindowPadding = -time.Second },
		func(c *Config) { c.MaxConcurrency = 0 },
	}
	for i, mutate := range bad {
		c := createDefaultConfig()
		mutate(c)
		if c.Validate() == nil {
			t.Errorf("case %d: expected an error", i)
		}
	}
}
