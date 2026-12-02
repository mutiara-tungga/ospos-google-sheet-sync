package mariadb

import (
	"context"
	"database/sql"
)

// IMariaDB describes the database operations used by MariaDB repositories.
type IMariaDB interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}
