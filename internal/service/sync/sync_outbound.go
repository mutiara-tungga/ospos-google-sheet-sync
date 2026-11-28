package sync

import (
	"context"

	"golang-rest-api/internal/entities"
)

// ProductRepository is the outbound port for reading products from the database.
type ProductRepository interface {
	FetchProducts(ctx context.Context) ([]entities.Product, error)
}

// SheetWriter is the outbound port for writing products to Google Sheets.
type SheetWriter interface {
	WriteProducts(ctx context.Context, products []entities.Product) error
}

// Notifier is the outbound port for sending failure alerts.
type Notifier interface {
	NotifySyncError(ctx context.Context, syncErr error) error
}
