package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-rest-api/config"
	"golang-rest-api/internal/adapters/secondary/googlesheet"
	mariadbProduct "golang-rest-api/internal/adapters/secondary/mariadb/product"
	"golang-rest-api/internal/adapters/secondary/telegram"
	"golang-rest-api/internal/infrastructure/mariadb"
	syncService "golang-rest-api/internal/service/sync"
	"golang-rest-api/pkg/log"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	// 1. Load config
	config.LoadEnvConfig()
	cfg := config.Get()

	// 2. Init logger
	log.InitLogger(log.LoggerMetaData{
		LogLevel:   "",
		Service:    cfg.AppName + "-sync",
		AppVersion: "v0.0.0",
	})

	// 3. Init Telegram notifier (optional — silently disabled if token/chatID empty)
	notifier := telegram.NewNotifier(cfg.TelegramBotToken, cfg.TelegramChatID)

	// 4. Connect to MariaDB
	log.Info(ctx, "Connecting to MariaDB")
	db, err := mariadb.NewConnection(mariadb.Config{
		Host:     cfg.MariaDBHost,
		Port:     cfg.MariaDBPort,
		User:     cfg.MariaDBUser,
		Password: cfg.MariaDBPass,
		Database: cfg.MariaDBDatabase,
	})
	if err != nil {
		connErr := fmt.Errorf("failed to connect to MariaDB: %w", err)
		_ = notifier.NotifySyncError(ctx, connErr)
		return connErr
	}
	defer db.Close()
	log.Info(ctx, "Connected to MariaDB")

	// 5. Init Google Sheets writer
	log.Info(ctx, "Initializing Google Sheets client")
	sheetWriter, err := googlesheet.NewWriter(ctx,
		cfg.GSheetCredentialsFile,
		cfg.GSheetSpreadsheetID,
		cfg.GSheetSheetName,
	)
	if err != nil {
		sheetErr := fmt.Errorf("failed to init Google Sheets writer: %w", err)
		_ = notifier.NotifySyncError(ctx, sheetErr)
		return sheetErr
	}
	log.Info(ctx, "Google Sheets client ready")

	// 6. Wire service
	productRepo := mariadbProduct.NewRepository(db)
	svc := syncService.NewService(productRepo, sheetWriter, notifier)

	// 7. Run initial sync on startup
	log.Info(ctx, "Running initial sync")
	if err := svc.SyncProducts(ctx); err != nil {
		log.Error(ctx, "Initial sync failed", err)
		// Continue anyway — the ticker will retry
	}

	// 8. Parse sync interval
	interval, err := time.ParseDuration(cfg.SyncInterval)
	if err != nil {
		return fmt.Errorf("invalid SYNC_INTERVAL %q: %w", cfg.SyncInterval, err)
	}

	// 9. Start ticker
	log.Info(ctx, fmt.Sprintf("Starting sync ticker every %s", interval))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			log.Info(ctx, "Ticker fired — starting sync")
			if err := svc.SyncProducts(ctx); err != nil {
				log.Error(ctx, "Scheduled sync failed", err)
			}
		case <-ctx.Done():
			log.Info(ctx, "Shutdown signal received — stopping sync service")
			return nil
		}
	}
}
