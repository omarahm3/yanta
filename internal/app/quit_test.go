package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeBus struct {
	mu        sync.Mutex
	listeners map[string]func()
	emitted   []string
	offCalls  int
}

func newFakeBus() *fakeBus {
	return &fakeBus{listeners: map[string]func(){}}
}

func (b *fakeBus) on(name string, cb func()) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.listeners[name] = cb
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.offCalls++
		delete(b.listeners, name)
	}
}

func (b *fakeBus) emit(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.emitted = append(b.emitted, name)
}

func (b *fakeBus) fire(name string) {
	b.mu.Lock()
	cb := b.listeners[name]
	b.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func TestFlushThenQuit(t *testing.T) {
	t.Run("quits once after the ack, even if acked twice", func(t *testing.T) {
		bus := newFakeBus()
		var quits atomic.Int32
		done := make(chan struct{})

		flushThenQuit(bus.on, bus.emit, func() {
			quits.Add(1)
			close(done)
		}, time.Hour)

		assert.Equal(t, []string{"yanta/app/flush-dirty"}, bus.emitted)
		bus.fire("yanta/app/flush-dirty:ack")
		bus.fire("yanta/app/flush-dirty:ack")

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("quit was not called after ack")
		}
		time.Sleep(20 * time.Millisecond)
		assert.Equal(t, int32(1), quits.Load())
		bus.mu.Lock()
		defer bus.mu.Unlock()
		assert.Equal(t, 1, bus.offCalls)
	})

	t.Run("quits once after the timeout with no ack", func(t *testing.T) {
		bus := newFakeBus()
		var quits atomic.Int32
		done := make(chan struct{})

		flushThenQuit(bus.on, bus.emit, func() {
			quits.Add(1)
			close(done)
		}, 20*time.Millisecond)

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("quit was not called after timeout")
		}
		require.Equal(t, int32(1), quits.Load())
	})
}
