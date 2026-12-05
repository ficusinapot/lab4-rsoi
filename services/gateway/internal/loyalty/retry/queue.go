package retry

import "sync"

type Queue struct {
	mu      sync.Mutex
	pending map[string]int
}

func NewQueue() *Queue {
	return &Queue{pending: make(map[string]int)}
}

func (q *Queue) enqueue(user string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending[user]++
}

func (q *Queue) takeBatch() map[string]int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		return nil
	}
	batch := q.pending
	q.pending = make(map[string]int)
	return batch
}

func (q *Queue) requeue(batch map[string]int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for user, count := range batch {
		q.pending[user] += count
	}
}
