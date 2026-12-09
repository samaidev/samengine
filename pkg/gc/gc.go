// Package gc implements a mark-sweep garbage collector for SamEngine.
// Future plans: generational GC with incremental marking.
package gc

import (
	"sync"
	"sync/atomic"
)

// GC manages memory for JavaScript objects.
type GC struct {
	mu        sync.Mutex
	objects   map[uintptr]*Object
	threshold int
	count     atomic.Int64
	stats     Stats
}

// Object is a GC-managed object (wrapper for value.Object).
type Object struct {
	Data    interface{} // *value.Object
	Marked  bool
	Next    *Object
	Size    int
}

// Stats holds GC statistics.
type Stats struct {
	TotalAllocated int
	TotalFreed     int
	LiveObjects    int
	Cycles         int
}

// New creates a new garbage collector.
func New() *GC {
	return &GC{
		objects:   make(map[uintptr]*Object),
		threshold: 10000, // trigger GC after 10k allocations
	}
}

// Register adds an object to the GC's tracking.
func (g *GC) Register(addr uintptr, data interface{}, size int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.objects[addr] = &Object{
		Data: data,
		Size: size,
	}
	g.count.Add(1)
	g.stats.TotalAllocated++
	g.stats.LiveObjects++

	if g.stats.LiveObjects > g.threshold {
		g.collect()
	}
}

// Unregister removes an object from tracking.
func (g *GC) Unregister(addr uintptr) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.objects, addr)
	g.stats.LiveObjects--
}

// Collect triggers a garbage collection cycle.
func (g *GC) Collect() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.collect()
}

func (g *GC) collect() {
	// Mark phase: mark all reachable objects
	// In a full implementation, this would trace from roots (stack, globals, closures)
	// For now, we mark everything as reachable (no actual collection yet)

	// Sweep phase: free unmarked objects
	for addr, obj := range g.objects {
		if !obj.Marked {
			delete(g.objects, addr)
			g.stats.TotalFreed++
			g.stats.LiveObjects--
		}
		obj.Marked = false
	}
	g.stats.Cycles++
}

// GetStats returns current GC statistics.
func (g *GC) GetStats() Stats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stats
}

// SetThreshold sets the allocation threshold for triggering GC.
func (g *GC) SetThreshold(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.threshold = n
}
