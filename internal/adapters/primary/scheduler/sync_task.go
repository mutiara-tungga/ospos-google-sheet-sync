package scheduler

import (
	"context"

	syncService "golang-rest-api/internal/service/sync"
)

// SyncTask adapts the sync use case to a task callable by the periodic manager.
type SyncTask struct {
	useCase syncService.SyncUseCase
}

// NewSyncTask creates a task adapter for the sync use case.
func NewSyncTask(useCase syncService.SyncUseCase) *SyncTask {
	return &SyncTask{useCase: useCase}
}

// Run delegates to the sync use case.
func (t *SyncTask) Run(ctx context.Context) error {
	return t.useCase.SyncProducts(ctx)
}
