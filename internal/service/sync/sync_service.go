package sync

import (
	"context"
	"fmt"

	"golang-rest-api/pkg/log"
)

// Ensure Service implements SyncUseCase.
var _ SyncUseCase = (*Service)(nil)

// Service orchestrates reading products from the database, writing them to Google Sheets,
// and sending alerts on failure.
type Service struct {
	products ProductRepository
	sheet    SheetWriter
	notifier Notifier
}

type Dependencies struct {
	Products ProductRepository
	Sheet    SheetWriter
	Notifier Notifier
}

// NewService creates a new sync service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		products: dependencies.Products,
		sheet:    dependencies.Sheet,
		notifier: dependencies.Notifier,
	}
}

// SyncProducts fetches all products and writes them to Google Sheets.
// On error, it sends an alert via the configured Notifier.
func (s *Service) SyncProducts(ctx context.Context) error {
	log.Info(ctx, "Starting product sync")

	products, err := s.products.FetchProducts(ctx)
	if err != nil {
		syncErr := fmt.Errorf("sync: failed to fetch products: %w", err)
		s.alertError(ctx, syncErr)
		return syncErr
	}

	log.Info(ctx, fmt.Sprintf("Fetched %d products from MariaDB", len(products)))

	if err := s.sheet.WriteProducts(ctx, products); err != nil {
		syncErr := fmt.Errorf("sync: failed to write products to sheet: %w", err)
		s.alertError(ctx, syncErr)
		return syncErr
	}

	log.Info(ctx, fmt.Sprintf("Successfully synced %d products to Google Sheets", len(products)))

	return nil
}

func (s *Service) alertError(ctx context.Context, syncErr error) {
	if s.notifier == nil {
		return
	}
	if err := s.notifier.NotifySyncError(ctx, syncErr); err != nil {
		log.Error(ctx, "Failed to send failure alert", err)
	}
}
