package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
	"git.subcult.tv/PatrickFanella/llama-line/internal/logger"
	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
	"git.subcult.tv/PatrickFanella/llama-line/internal/server"
)

func main() {
	configPath := flag.String("config", "config.yaml", "Path to config file")
	logLevel := flag.String("log-level", "", "Override log level (debug|info|warn|error)")
	version := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *version {
		fmt.Println("llama-line v0.1.0")
		os.Exit(0)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	config.ApplyEnv(cfg)
	config.ApplyCLI(cfg, config.CLIFlags{ConfigPath: *configPath, LogLevel: *logLevel})

	log := logger.New(cfg.LogLevel)
	log.Info("llama-line starting", "listen_addr", cfg.ListenAddr, "ollama_url", cfg.OllamaURL)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	q := queue.New(cfg.MaxQueueDepth)
	fwd := proxy.New(cfg.OllamaURL, cfg.OllamaRetryMaxSecs, log)
	requestTimeout := time.Duration(cfg.RequestTimeoutSecs) * time.Second
	queueWaitTimeout := time.Duration(cfg.QueueWaitTimeoutSecs) * time.Second
	dispatcher := queue.NewDispatcher(q, fwd.Forward, requestTimeout, queueWaitTimeout)

	go dispatcher.Run(ctx)

	srv := server.New(cfg, q, fwd, log)
	if err := srv.ListenAndServe(ctx); err != nil {
		log.Error("server error", "err", err)
		os.Exit(1)
	}

	log.Info("llama-line shutting down")
}
