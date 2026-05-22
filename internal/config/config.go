package config

// APIKey identifies a client allowed to use the broker.
type APIKey struct {
	Name string `yaml:"name"`
	Key  string `yaml:"key"`
}

// Config holds all tuneable broker settings.
type Config struct {
	ListenAddr            string   `yaml:"listen_addr"`
	OllamaURL             string   `yaml:"ollama_url"`
	MaxQueueDepth         int      `yaml:"max_queue_depth"`
	RequestTimeoutSecs    int      `yaml:"request_timeout_secs"`
	QueueWaitTimeoutSecs  int      `yaml:"queue_wait_timeout_secs"`
	HeartbeatIntervalSecs int      `yaml:"heartbeat_interval_secs"`
	OllamaRetryMaxSecs    int      `yaml:"ollama_retry_max_secs"`
	LogLevel              string   `yaml:"log_level"`
	Keys                  []APIKey `yaml:"keys"`
}
