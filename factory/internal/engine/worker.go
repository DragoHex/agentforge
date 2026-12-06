package engine

import (
	"context"
	"sync"
	"time"

	"agentforge/factory/internal/db"
)

type WorkerPool struct {
	db           *db.DB
	engine       *Engine
	concurrency  int
	pollInterval time.Duration
	stopCh       chan struct{}
	wg           sync.WaitGroup
	runningMu    sync.Mutex
	runningTasks map[string]bool
}

func NewWorkerPool(database *db.DB, eng *Engine, concurrency int) *WorkerPool {
	if concurrency <= 0 {
		concurrency = 1
	}
	return &WorkerPool{
		db:           database,
		engine:       eng,
		concurrency:  concurrency,
		pollInterval: 500 * time.Millisecond,
		stopCh:       make(chan struct{}),
		runningTasks: make(map[string]bool),
	}
}

func (wp *WorkerPool) SetPollInterval(d time.Duration) {
	wp.pollInterval = d
}

func (wp *WorkerPool) Start(ctx context.Context) {
	sem := make(chan struct{}, wp.concurrency)
	ticker := time.NewTicker(wp.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			wp.wg.Wait()
			return
		case <-wp.stopCh:
			wp.wg.Wait()
			return
		case <-ticker.C:
			pending, err := wp.db.ListTasksByStatus(ctx, "pending")
			if err != nil || len(pending) == 0 {
				continue
			}

			for _, t := range pending {
				wp.runningMu.Lock()
				if wp.runningTasks[t.ID] {
					wp.runningMu.Unlock()
					continue
				}
				wp.runningTasks[t.ID] = true
				wp.runningMu.Unlock()

				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					return
				case <-wp.stopCh:
					return
				}

				wp.wg.Add(1)
				go func(task *db.Task) {
					defer func() {
						<-sem
						wp.runningMu.Lock()
						delete(wp.runningTasks, task.ID)
						wp.runningMu.Unlock()
						wp.wg.Done()
					}()

					current, err := wp.db.GetTask(ctx, task.ID)
					if err != nil || current.Status != "pending" {
						return
					}

					_ = wp.engine.ExecuteTask(ctx, current)
				}(t)
			}
		}
	}
}

func (wp *WorkerPool) Stop() {
	select {
	case <-wp.stopCh:
	default:
		close(wp.stopCh)
	}
	wp.wg.Wait()
}
