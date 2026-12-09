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
	config.LoadEnvConfig()
	cfg := config.Get()
	interval, err := time.ParseDuration(cfg.SyncInterval)
	if err != nil {
		return fmt.Errorf("invalid SYNC_INTERVAL %q: %w", cfg.SyncInterval, err)
	}

	log.InitLogger(log.LoggerMetaData{
		LogLevel:    "",
		Service:     cfg.AppName + "-sync",
		AppVersion:  "v0.0.0",
		LogFilePath: cfg.LogFilePath,
	})

	notifier := telegram.NewNotifier(cfg.TelegramBotToken, cfg.TelegramChatID)

	db, err := connectMariaDB(ctx, mariadb.Config{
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
		notifyStartupFailure(ctx, startupFailureParams{notifier: notifier, err: err})
		return err
	}
	defer db.Close()

	sheetWriter, err := newSheetWriter(ctx, sheetWriterConfig{
		CredentialsFile: cfg.GSheetCredentialsFile,
		SpreadsheetID:   cfg.GSheetSpreadsheetID,
		SheetName:       cfg.GSheetSheetName,
	})
	if err != nil {
		notifyStartupFailure(ctx, startupFailureParams{notifier: notifier, err: err})
		return err
	}

	productRepo := mariadbProduct.NewRepository(db)
	svc := syncService.NewService(syncService.Dependencies{
		Products: productRepo,
		Sheet:    sheetWriter,
		Notifier: notifier,
	})

	manager := periodic.NewManager()
	syncTask := primaryScheduler.NewSyncTask(svc)
	manager.Register(periodic.Job{Name: "product sync", Interval: interval, Task: syncTask.Run})
	return manager.Run(ctx)
}

func connectMariaDB(ctx context.Context, cfg mariadb.Config) (mariadb.MariaDB, error) {
	log.Info(ctx, "Connecting to MariaDB")
	db, err := mariadb.NewConnection(cfg)
	if err != nil {
		return mariadb.MariaDB{}, pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("failed to connect to MariaDB", "MARIADB_CONNECT_FAILED"),
			OriginalError: err,
		})
	}
	log.Info(ctx, "Connected to MariaDB")
	return db, nil
}

type sheetWriterConfig struct {
	CredentialsFile string
	SpreadsheetID   string
	SheetName       string
}

func newSheetWriter(ctx context.Context, cfg sheetWriterConfig) (*googleSheetProduct.Writer, error) {
	log.Info(ctx, "Initializing Google Sheets client")
	sheetsService, err := googleSheetsInfra.NewGoogleSheetsService(ctx, cfg.CredentialsFile)
	if err != nil {
		return nil, pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("failed to initialize Google Sheets client", "GOOGLE_SHEETS_INIT_FAILED"),
			OriginalError: err,
		})
	}

	sheetWriter, err := googleSheetProduct.NewWriterWithService(googleSheetProduct.WriterConfig{
		Service:       sheetsService,
		SpreadsheetID: cfg.SpreadsheetID,
		SheetName:     cfg.SheetName,
	})
	if err != nil {
		return nil, err
	}
	log.Info(ctx, "Google Sheets client ready")
	return sheetWriter, nil
}

type startupFailureParams struct {
	notifier *telegram.Notifier
	err      error
}

func notifyStartupFailure(ctx context.Context, params startupFailureParams) {
	message := fmt.Sprintf("Application startup failed: %v", pkgErr.OriginalError(params.err))
	if err := params.notifier.Notify(ctx, message); err != nil {
		log.Error(ctx, "Failed to send startup failure notification", err)
	}
}
