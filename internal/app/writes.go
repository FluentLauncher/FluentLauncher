package app

import (
	"log/slog"
	"sync"
)

// The UI submits snapshots in order. A non-coalescible operation (use,
// reset or import) is a barrier: later edits must not cross it.
type writeQueue struct {
	mu      sync.Mutex
	pending []writeTask
	done    chan struct{}
}

type writeTask struct {
	key string
	run func()
}

func (q *writeQueue) submit(key string, run func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if key != "" {
		for i := len(q.pending) - 1; i >= 0 && q.pending[i].key != ""; i-- {
			if q.pending[i].key == key {
				q.pending[i].run = run
				return
			}
		}
	}
	q.pending = append(q.pending, writeTask{key, run})
	if q.done == nil {
		q.done = make(chan struct{})
		go q.drain()
	}
}

func (q *writeQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.pending = nil
			close(q.done)
			q.done = nil
			q.mu.Unlock()
			return
		}
		task := q.pending[0]
		q.pending[0] = writeTask{}
		q.pending = q.pending[1:]
		q.mu.Unlock()
		task.run()
	}
}

func (q *writeQueue) wait() {
	q.mu.Lock()
	done := q.done
	q.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (a *App) queueWrite(key string, save func() error) {
	a.writes.submit(key, func() {
		if err := save(); err != nil {
			slog.Error("persistence_failed", "error", err)
			a.publishUpdate(func() { a.settingsNotice = ""; a.settingsError = err.Error(); a.notice = err.Error() })
		}
	})
}
