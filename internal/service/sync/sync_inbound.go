package sync

import "context"

// SyncUseCase is the inbound port for triggering a product sync.
type SyncUseCase interface {
	SyncProducts(ctx context.Context) error
}
