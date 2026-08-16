package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/fulfillment/internal/config"
	"example.com/fulfillment/internal/queue"
	"example.com/fulfillment/internal/server"
	"example.com/fulfillment/internal/service"
	"example.com/fulfillment/internal/store"
	"example.com/fulfillment/internal/workflow"
)

func main() {
	cfg := config.Load()
	st := store.New()
	reg := workflow.NewRegistry()
	svc := service.New(st, reg)

	q := queue.New(cfg.QueueWorkers, 64, svc.HandleJob)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)

	srv := server.New(svc, cfg.Port)
	errCh := make(chan error, 1)
	go func() {
		log.Printf("fulfillment service listening on port %d", cfg.Port)
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Printf("server error: %v", err)
	case sig := <-sigCh:
		log.Printf("received signal %v, shutting down", sig)
	}

	q.Stop()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Duration(cfg.ShutdownTimeout)*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
