// Package periodic runs registered jobs on independent intervals.
package periodic

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang-rest-api/pkg/log"
)

// Task runs one unit of work.
type Task func(context.Context) error

type job struct {
	name     string
	interval time.Duration
	task     Task
}

// Manager coordinates multiple periodic jobs.
type Manager struct {
	jobs []job
}

// NewManager creates an empty periodic job manager.
func NewManager() *Manager {
	return &Manager{}
}

// Register adds a job. Interval and task validation is performed by Run.
func (m *Manager) Register(name string, interval time.Duration, task Task) {
	m.jobs = append(m.jobs, job{name: name, interval: interval, task: task})
}

// Run validates and starts every registered job until ctx is canceled.
// Each job runs immediately and then on its own ticker. A task failure is
// logged, and that job continues on its next tick.
func (m *Manager) Run(ctx context.Context) error {
	if len(m.jobs) == 0 {
		return fmt.Errorf("periodic: no jobs registered")
	}
	for _, job := range m.jobs {
		if job.interval <= 0 {
			return fmt.Errorf("periodic: job %q interval must be greater than zero", job.name)
		}
		if job.task == nil {
			return fmt.Errorf("periodic: job %q task must not be nil", job.name)
		}
	}

	var workers sync.WaitGroup
	for _, registeredJob := range m.jobs {
		workers.Add(1)
		go func(job job) {
			defer workers.Done()
			runJob(ctx, job)
		}(registeredJob)
	}

	<-ctx.Done()
	workers.Wait()
	log.Info(ctx, "Periodic manager stopped")
	return nil
}

func runJob(ctx context.Context, job job) {
	if ctx.Err() != nil {
		return
	}
	ticker := time.NewTicker(job.interval)
	defer ticker.Stop()

	run := func() {
		if err := job.task(ctx); err != nil {
			log.Error(ctx, fmt.Sprintf("Periodic job %q failed; retrying on the next interval", job.name), err)
		}
	}

	log.Info(ctx, fmt.Sprintf("Starting periodic job %q", job.name))
	run()
	for {
		select {
		case <-ticker.C:
			run()
		case <-ctx.Done():
			return
		}
	}
}
