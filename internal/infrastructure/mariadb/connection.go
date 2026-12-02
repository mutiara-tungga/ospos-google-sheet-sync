package mariadb

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config holds the MariaDB connection parameters.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

// MariaDB embeds sql.DB so its standard methods remain available and can be extended.
type MariaDB struct {
	*sql.DB
}

var _ IMariaDB = MariaDB{}

// NewConnection opens a MariaDB connection pool and verifies it with a ping.
func NewConnection(cfg Config) (MariaDB, error) {
	dsnConfig := mysql.Config{
		User:      cfg.User,
		Passwd:    cfg.Password,
		Net:       "tcp",
		Addr:      net.JoinHostPort(cfg.Host, cfg.Port),
		DBName:    cfg.Database,
		ParseTime: true,
		Params:    map[string]string{"charset": "utf8mb4"},
	}
	dsn := dsnConfig.FormatDSN()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return MariaDB{}, fmt.Errorf("mariadb: failed to open connection: %w", err)
	}

	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return MariaDB{}, fmt.Errorf("mariadb: failed to ping: %w", err)
	}

	return MariaDB{DB: db}, nil
}
