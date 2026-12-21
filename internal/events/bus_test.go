package events

import (
	"sync"
	"testing"
)

func TestEventBus_EmitRacingConnect(t *testing.T) {
	const n = 100
	for round := 0; round < 50; round++ {
		eb := NewEventBus()
		var mu sync.Mutex
		got := map[int]int{}
		record := func(_ string, data any) {
			mu.Lock()
			got[data.(int)]++
			mu.Unlock()
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				eb.Emit("e", i)
			}(i)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			eb.connect(nil, nil, record)
		}()
		close(start)
		wg.Wait()

		mu.Lock()
		if len(got) != n {
			t.Fatalf("round %d: delivered %d distinct events, want %d", round, len(got), n)
		}
		for i, c := range got {
			if c != 1 {
				t.Fatalf("round %d: event %d delivered %d times", round, i, c)
			}
		}
		mu.Unlock()
	}
}
