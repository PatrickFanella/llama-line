package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
)

const validYAML = `
listen_addr: "0.0.0.0:11434"
ollama_url: "http://127.0.0.1:11435"
max_queue_depth: 10
request_timeout_secs: 120
queue_wait_timeout_secs: 240
heartbeat_interval_secs: 3
ollama_retry_max_secs: 30
log_level: debug
keys:
  - name: test-app
    key: secret123
`

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "config-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return f.Name()
}

func TestLoad_PopulatesAllFields(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ListenAddr != "0.0.0.0:11434" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr)
	}
	if cfg.OllamaURL != "http://127.0.0.1:11435" {
		t.Errorf("OllamaURL = %q", cfg.OllamaURL)
	}
	if cfg.MaxQueueDepth != 10 {
		t.Errorf("MaxQueueDepth = %d", cfg.MaxQueueDepth)
	}
	if cfg.RequestTimeoutSecs != 120 {
		t.Errorf("RequestTimeoutSecs = %d", cfg.RequestTimeoutSecs)
	}
	if cfg.QueueWaitTimeoutSecs != 240 {
		t.Errorf("QueueWaitTimeoutSecs = %d", cfg.QueueWaitTimeoutSecs)
	}
	if cfg.HeartbeatIntervalSecs != 3 {
		t.Errorf("HeartbeatIntervalSecs = %d", cfg.HeartbeatIntervalSecs)
	}
	if cfg.OllamaRetryMaxSecs != 30 {
		t.Errorf("OllamaRetryMaxSecs = %d", cfg.OllamaRetryMaxSecs)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q", cfg.LogLevel)
	}
	if len(cfg.Keys) != 1 || cfg.Keys[0].Name != "test-app" || cfg.Keys[0].Key != "secret123" {
		t.Errorf("Keys = %+v", cfg.Keys)
	}
}

func TestLoad_AppliesDefaults(t *testing.T) {
	path := writeTemp(t, "listen_addr: \":8080\"\nollama_url: \"http://localhost:11434\"\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MaxQueueDepth != 20 {
		t.Errorf("default MaxQueueDepth = %d, want 20", cfg.MaxQueueDepth)
	}
	if cfg.RequestTimeoutSecs != 300 {
		t.Errorf("default RequestTimeoutSecs = %d, want 300", cfg.RequestTimeoutSecs)
	}
	if cfg.QueueWaitTimeoutSecs != 600 {
		t.Errorf("default QueueWaitTimeoutSecs = %d, want 600", cfg.QueueWaitTimeoutSecs)
	}
	if cfg.HeartbeatIntervalSecs != 5 {
		t.Errorf("default HeartbeatIntervalSecs = %d, want 5", cfg.HeartbeatIntervalSecs)
	}
	if cfg.OllamaRetryMaxSecs != 60 {
		t.Errorf("default OllamaRetryMaxSecs = %d, want 60", cfg.OllamaRetryMaxSecs)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("default LogLevel = %q, want info", cfg.LogLevel)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.yaml")
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	path := writeTemp(t, ":\tinvalid: [yaml")
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestApplyEnv_OverridesYAML(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, _ := config.Load(path)

	t.Setenv("LLAMA_LINE_LOG_LEVEL", "warn")
	t.Setenv("LLAMA_LINE_MAX_QUEUE_DEPTH", "5")
	config.ApplyEnv(cfg)

	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn", cfg.LogLevel)
	}
	if cfg.MaxQueueDepth != 5 {
		t.Errorf("MaxQueueDepth = %d, want 5", cfg.MaxQueueDepth)
	}
}

func TestApplyEnv_UnsetPreservesYAML(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, _ := config.Load(path)
	os.Unsetenv("LLAMA_LINE_LOG_LEVEL")
	config.ApplyEnv(cfg)
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug (from YAML)", cfg.LogLevel)
	}
}

func TestApplyEnv_InvalidIntPreservesYAML(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, _ := config.Load(path)
	t.Setenv("LLAMA_LINE_MAX_QUEUE_DEPTH", "notanumber")
	config.ApplyEnv(cfg)
	if cfg.MaxQueueDepth != 10 {
		t.Errorf("MaxQueueDepth = %d, want 10 (YAML value preserved)", cfg.MaxQueueDepth)
	}
}

func TestApplyCLI_OverridesEnv(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, _ := config.Load(path)
	t.Setenv("LLAMA_LINE_LOG_LEVEL", "debug")
	config.ApplyEnv(cfg)
	config.ApplyCLI(cfg, config.CLIFlags{LogLevel: "warn"})
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn (CLI wins)", cfg.LogLevel)
	}
}

func TestApplyCLI_EmptyFlagPreservesValue(t *testing.T) {
	path := writeTemp(t, validYAML)
	cfg, _ := config.Load(path)
	config.ApplyCLI(cfg, config.CLIFlags{})
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug (unchanged)", cfg.LogLevel)
	}
}
