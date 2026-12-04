package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-rest-api/config"
	primaryScheduler "golang-rest-api/internal/adapters/primary/scheduler"
	googleSheetProduct "golang-rest-api/internal/adapters/secondary/googlesheet/product"
	mariadbProduct "golang-rest-api/internal/adapters/secondary/mariadb/product"
	"golang-rest-api/internal/adapters/secondary/telegram"
	googleSheetsInfra "golang-rest-api/internal/infrastructure/googlesheet"
	"golang-rest-api/internal/infrastructure/mariadb"
	"golang-rest-api/internal/infrastructure/periodic"
	syncService "golang-rest-api/internal/service/sync"
	pkgErr "golang-rest-api/pkg/error"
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
	interval, err := time.ParseDuration(cfg.SyncInterval)
	if err != nil {
		return fmt.Errorf("invalid SYNC_INTERVAL %q: %w", cfg.SyncInterval, err)
	}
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
		Host:            cfg.MariaDBHost,
		Port:            cfg.MariaDBPort,
		User:            cfg.MariaDBUser,
		Password:        cfg.MariaDBPass,
		Database:        cfg.MariaDBDatabase,
		MaxOpenConns:    cfg.MariaDBMaxOpenConns,
		MaxIdleConns:    cfg.MariaDBMaxIdleConns,
		ConnMaxLifetime: cfg.MariaDBConnMaxLifetime,
	})
	if err != nil {
		connErr := pkgErr.WrapAndLog(pkgErr.WrapAndLogParams{
			Context:       ctx,
			CustomError:   pkgErr.NewInternalError("failed to connect to MariaDB", "MARIADB_CONNECT_FAILED"),
			OriginalError: err,
		})
		notifyStartupFailure(ctx, notifier, connErr)
		return connErr
	}
	defer db.Close()
	log.Info(ctx, "Connected to MariaDB")

	// 5. Init Google Sheets writer
	log.Info(ctx, "Initializing Google Sheets client")
	sheetsService, err := googleSheetsInfra.NewGoogleSheetsService(ctx,
		cfg.GSheetCredentialsFile,
	)
	if err != nil {
		sheetErr := pkgErr.WrapAndLog(pkgErr.WrapAndLogParams{
			Context:       ctx,
			CustomError:   pkgErr.NewInternalError("failed to initialize Google Sheets client", "GOOGLE_SHEETS_INIT_FAILED"),
			OriginalError: err,
		})
		notifyStartupFailure(ctx, notifier, sheetErr)
		return sheetErr
	}
	sheetWriter, err := googleSheetProduct.NewWriterWithService(
		googleSheetProduct.WriterConfig{
			Service:       sheetsService,
			SpreadsheetID: cfg.GSheetSpreadsheetID,
			SheetName:     cfg.GSheetSheetName,
		},
	)
	if err != nil {
		notifyStartupFailure(ctx, notifier, err)
		return err
	}
	log.Info(ctx, "Google Sheets client ready")

	// 6. Wire service
	productRepo := mariadbProduct.NewRepository(db)
	svc := syncService.NewService(syncService.Dependencies{
		Products: productRepo,
		Sheet:    sheetWriter,
		Notifier: notifier,
	})

	// 7. Register scheduled tasks with the periodic manager.
	manager := periodic.NewManager()
	syncTask := primaryScheduler.NewSyncTask(svc)
	manager.Register(periodic.Job{Name: "product sync", Interval: interval, Task: syncTask.Run})
	return manager.Run(ctx)
}

func notifyStartupFailure(ctx context.Context, notifier *telegram.Notifier, startupErr error) {
	if err := notifier.Notify(ctx, fmt.Sprintf("Application startup failed: %v", startupErr)); err != nil {
		log.Error(ctx, "Failed to send startup failure notification", err)
	}
}
