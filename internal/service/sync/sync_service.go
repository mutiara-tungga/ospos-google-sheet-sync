package sync

import (
	"context"
	"fmt"
	"time"

	pkgErr "golang-rest-api/pkg/error"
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
func (s *Service) SyncProducts(ctx context.Context) (err error) {
	log.Info(ctx, "Starting product sync")
	defer func() {
		if err != nil {
			s.alertError(ctx, err)
		}
	}()

	products, err := s.products.FetchProducts(ctx)
	if err != nil {
		return fmt.Errorf("sync: failed to fetch products: %w", err)
	}

	log.Info(ctx, fmt.Sprintf("Fetched %d products from MariaDB", len(products)))

	if err := s.sheet.WriteProducts(ctx, products); err != nil {
		return fmt.Errorf("sync: failed to write products to sheet: %w", err)
	}

	log.Info(ctx, fmt.Sprintf("Successfully synced %d products to Google Sheets", len(products)))

	return nil
}

func (s *Service) alertError(ctx context.Context, syncErr error) {
	if s.notifier == nil {
		return
	}
	message := fmt.Sprintf(
		"Product sync failed at %s.\nError: %v\nThe sync will retry on the next cycle.",
		time.Now().Format(time.RFC3339),
		pkgErr.OriginalError(syncErr),
	)
	if err := s.notifier.Notify(ctx, message); err != nil {
		log.Error(ctx, "Failed to send failure alert", err)
	}
}
