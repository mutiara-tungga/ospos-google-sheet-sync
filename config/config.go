package config

import (
	"sync"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type envConfig struct {
	AppName     string `env:"APP_NAME" envDefault:"ospos-google-sheet-sync"`
	LogFilePath string `env:"LOG_FILE_PATH" envDefault:"logs/sync.log"`

	// MariaDB (OSPOS, read-only)
	MariaDBHost            string        `env:"MARIADB_HOST" envDefault:"127.0.0.1"`
	MariaDBPort            string        `env:"MARIADB_PORT" envDefault:"3306"`
	MariaDBUser            string        `env:"MARIADB_USER"`
	MariaDBPass            string        `env:"MARIADB_PASS"`
	MariaDBDatabase        string        `env:"MARIADB_DATABASE" envDefault:"ospos"`
	MariaDBMaxOpenConns    int           `env:"MARIADB_MAX_OPEN_CONNS" envDefault:"5"`
	MariaDBMaxIdleConns    int           `env:"MARIADB_MAX_IDLE_CONNS" envDefault:"2"`
	MariaDBConnMaxLifetime time.Duration `env:"MARIADB_CONN_MAX_LIFETIME" envDefault:"5m"`

	// Google Sheets
	GSheetCredentialsFile string `env:"GSHEET_CREDENTIALS_FILE" envDefault:"secrets/google-service-account.json"`
	GSheetSpreadsheetID   string `env:"GSHEET_SPREADSHEET_ID"`
	GSheetSheetName       string `env:"GSHEET_SHEET_NAME" envDefault:"Products"`

	// Sync
	SyncInterval string `env:"SYNC_INTERVAL" envDefault:"1h"`

	// Telegram Alerts (optional)
	TelegramBotToken string `env:"TELEGRAM_BOT_TOKEN"`
	TelegramChatID   string `env:"TELEGRAM_CHAT_ID"`
}

var (
	envCfg *envConfig
	once   sync.Once
)

func Get() *envConfig {
	return envCfg
}

func LoadEnvConfig() {
	once.Do(func() {
		_ = godotenv.Overload()
		c := new(envConfig)
		if err := env.Parse(c); err != nil {
			panic(err)
		}
		envCfg = c
	})
}
