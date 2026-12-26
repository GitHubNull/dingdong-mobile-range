package cli

import "sync"

// DefaultRecordCapacity is the in-memory business request record ring size.
const DefaultRecordCapacity = 200

// Record is one non-/cli HTTP business request summary (never contains body/headers).
type Record struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     int    `json:"status"`
	DurationMs int64  `json:"durationMs"`
	Timestamp  string `json:"timestamp"`
}

// RecordRing is a bounded, concurrency-safe FIFO ring of request records.
type RecordRing struct {
	mu       sync.Mutex
	capacity int
	entries  []Record
	start    int
}

// NewRecordRing creates a ring with the given capacity (defaults to 200).
func NewRecordRing(capacity int) *RecordRing {
	if capacity <= 0 {
		capacity = DefaultRecordCapacity
	}
	return &RecordRing{capacity: capacity}
}

// Capacity returns the ring capacity.
func (r *RecordRing) Capacity() int {
	return r.capacity
}

// Add appends a record, overwriting the oldest entry when full.
func (r *RecordRing) Add(rec Record) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.entries) < r.capacity {
		r.entries = append(r.entries, rec)
		return
	}
	r.entries[r.start] = rec
	r.start = (r.start + 1) % r.capacity
}

// Count returns the number of stored records.
func (r *RecordRing) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// List returns records in chronological order; limit > 0 keeps the latest N.
func (r *RecordRing) List(limit int) []Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := len(r.entries)
	if total == 0 {
		return []Record{}
	}
	ordered := make([]Record, 0, total)
	for i := 0; i < total; i++ {
		idx := (r.start + i) % total
		ordered = append(ordered, r.entries[idx])
	}
	if limit > 0 && limit < len(ordered) {
		ordered = ordered[len(ordered)-limit:]
	}
	return ordered
}

// Reset clears all records and returns the number of removed entries.
func (r *RecordRing) Reset() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.entries)
	r.entries = nil
	r.start = 0
	return n
}
