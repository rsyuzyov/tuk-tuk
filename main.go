package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tuk-tuk/config"
	"tuk-tuk/manager"
	"tuk-tuk/server"
)

func main() {
	// Загрузка конфига
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Config: %v", err)
	}

	// Настройка логгера
	logger := setupLogger(cfg.Data.LogFile)

	logger.Printf("[INFO] Starting Tuk-Tuk on port %d", cfg.Port)

	// Инициализация менеджера
	mgr, err := manager.New(cfg, logger)
	if err != nil {
		logger.Fatalf("[FATAL] Manager: %v", err)
	}
	defer mgr.Close()

	// Запуск фоновой очистки
	stopCleanup := make(chan struct{})
	go mgr.StartCleanupRoutine(stopCleanup)

	// HTTP сервер
	srv, err := server.New(cfg, mgr, logger)
	if err != nil {
		logger.Fatalf("[FATAL] Server: %v", err)
	}

	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: srv.Handler(),
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh

		logger.Println("[INFO] Shutting down...")
		close(stopCleanup)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		httpServer.Shutdown(ctx)
	}()

	logger.Printf("[INFO] Server listening on :%d", cfg.Port)
	if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
		logger.Fatalf("[FATAL] Server: %v", err)
	}

	logger.Println("[INFO] Server stopped")
}

func setupLogger(logFile string) *log.Logger {
	// Пишем в stdout и в файл
	file, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("Cannot open log file: %v, using stdout only", err)
		return log.New(os.Stdout, "", log.LstdFlags)
	}

	multi := io.MultiWriter(os.Stdout, file)
	return log.New(multi, "", log.LstdFlags)
}
