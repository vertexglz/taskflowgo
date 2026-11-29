package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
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
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	repository, err := sqlite.NewRepository(initCtx, *db)
	cancel()
	if err != nil {
		return fmt.Errorf("initialize repository: %w", err)
	}
	defer repository.Close()
	srv := &http.Server{Addr: *addr, Handler: httpapi.New(service.NewTaskService(idgen.UUIDGenerator{}, repository)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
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
