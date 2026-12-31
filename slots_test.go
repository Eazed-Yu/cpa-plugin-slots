package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestContendedAdmissionAndDrain(t *testing.T) {
	l := newLimiter(3)
	var won atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	release := make(chan struct{})
	var ready sync.WaitGroup
	for i := range 128 {
		ready.Add(1)
		wg.Go(func() {
			<-start
			req := fmt.Sprint(i)
			accepted := l.acquire(req, "A")
			if accepted {
				won.Add(1)
				if !l.acquire(req, "A") {
					t.Error("same request lost its slot")
				}
			}
			ready.Done()
			<-release
			l.release(req)
			l.release(req)
		})
	}
	close(start)
	ready.Wait()
	if won.Load() != 3 || l.stats()["peak_per_credential"] != 3 {
		t.Error(l.stats())
	}
	close(release)
	wg.Wait()
	if len(l.held) != 0 || len(l.used) != 0 || l.released != 3 {
		t.Fatal(l.stats())
	}
}

func TestFailoverAndResize(t *testing.T) {
	l := newLimiter(2)
	l.acquire("x", "A")
	l.acquire("y", "B")
	l.acquire("z", "B")
	l.resize(1)
	if l.acquire("x", "B") || !l.acquire("w", "A") {
		t.Fatal("failed failover retained old slot")
	}
	l.release("z")
	if l.acquire("x", "B") || !l.acquire("y", "B") {
		t.Fatal("shrink must drain")
	}
	l.release("y")
	if !l.acquire("x", "B") {
		t.Fatal(l.stats())
	}
	l.resize(2)
	if !l.acquire("x", "A") || l.used["B"] != 0 || l.used["A"] != 2 {
		t.Fatal(l.stats())
	}
}
