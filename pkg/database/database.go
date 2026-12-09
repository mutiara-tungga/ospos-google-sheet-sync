package database

import (
	"context"
	"net/http"

	pkgErr "golang-rest-api/pkg/error"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	RecordNotFound = pkgErr.NewCustomError(pkgErr.CustomErrorParams{
		Message: "Record Not Found", ErrorCode: "RECORD_NOT_FOUND", StatusCode: http.StatusNotFound,
	})
)

type IPostgres interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, query string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) pgx.Row

	Get(ctx context.Context, request ScanRequest) error
	Select(ctx context.Context, request ScanRequest) error
}

type ScanRequest struct {
	Destination any
	Query       string
	Args        []any
}
