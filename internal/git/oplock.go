package git

import "sync"

// OperationLock serializes git operations on a repository across the whole app.
// The automatic sync manager and the manual sync/push/pull paths share ONE
// instance so their git subprocesses can never run concurrently on the same
// working tree — which would race on .git/index.lock and could leave a
// half-updated index or interleaved commits.
//
// Acquisition is non-blocking (TryAcquire): a caller that can't get the lock
// backs off rather than queueing, matching how both paths already behaved
// (auto-sync skips the tick; a manual op reports "already running").
//
// Document saves take the shared side (HoldShared) so a save never lands while
// a pull or rebase rewrites the working tree; TryAcquire waits for in-flight
// saves to finish and blocks new ones until release.
type OperationLock struct {
	mu       sync.Mutex
	cond     *sync.Cond
	inFlight bool
	holder   string
	sharers  int
}

// NewOperationLock returns a ready-to-use lock.
func NewOperationLock() *OperationLock {
	l := &OperationLock{}
	l.cond = sync.NewCond(&l.mu)
	return l
}

// TryAcquire takes the lock without queueing behind another git operation. On
// success it returns an idempotent release func and ok=true. If another
// operation holds it, it returns that operation's label as holder and ok=false.
func (l *OperationLock) TryAcquire(label string) (release func(), holder string, ok bool) {
	l.mu.Lock()
	if l.inFlight {
		h := l.holder
		l.mu.Unlock()
		return nil, h, false
	}
	l.inFlight = true
	l.holder = label
	for l.sharers > 0 {
		l.cond.Wait()
	}
	l.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			l.inFlight = false
			l.holder = ""
			l.cond.Broadcast()
			l.mu.Unlock()
		})
	}, "", true
}

// HoldShared waits until no git operation holds the lock, then keeps git
// operations out until the returned idempotent release func is called.
func (l *OperationLock) HoldShared() (release func()) {
	l.mu.Lock()
	for l.inFlight {
		l.cond.Wait()
	}
	l.sharers++
	l.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			l.sharers--
			l.cond.Broadcast()
			l.mu.Unlock()
		})
	}
}
