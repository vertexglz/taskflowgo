package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"taskflow/internal/httpapi"
	"taskflow/internal/idgen"
	"taskflow/internal/repository/sqlite"
	"taskflow/internal/service"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	db := flag.String("db", "data/taskflow.db", "SQLite database path")
	allowedHost := flag.String("allowed-host", "", "comma-separated additional allowed Host names for a non-loopback listener")
	flag.Parse()
	bindHost := ""
	if host, _, err := net.SplitHostPort(*addr); err == nil {
		bindHost = host
	}
	config := httpapi.Config{BindHost: bindHost}
	for _, host := range strings.Split(*allowedHost, ",") {
		if host = strings.TrimSpace(host); host != "" {
			config.AllowedHosts = append(config.AllowedHosts, host)
		}
	}
	if bindHost == "" || (bindHost != "localhost" && !net.ParseIP(bindHost).IsLoopback()) {
		log.Printf("TaskFlow: WARNING: listening on a non-loopback address; there is no authentication, restrict network access")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	repository, err := sqlite.NewRepository(initCtx, *db)
	cancel()
	if err != nil {
		return fmt.Errorf("initialize repository: %w", err)
	}
	defer func() {
		if err := repository.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()
	handler := httpapi.New(service.NewTaskService(idgen.UUIDGenerator{}, repository), config)
	srv := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.ListenAndServe() }()
	log.Printf("TaskFlow: http://%s (database: %s)", *addr, *db)
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
