package runtime

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyedMutexSerializesSameKeyAndCleansUp(t *testing.T) {
	km := NewKeyedMutex()
	unlock1, err := km.Lock(context.Background(), "tenant-a")
	if err != nil {
		t.Fatalf("Lock 1: %v", err)
	}

	ctxTimeout, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := km.Lock(ctxTimeout, "tenant-a"); err == nil {
		t.Fatal("expected timeout waiting on locked key tenant-a")
	}

	unlockB, err := km.Lock(context.Background(), "tenant-b")
	if err != nil {
		t.Fatalf("independent key tenant-b should lock immediately: %v", err)
	}
	unlockB()

	var acquired atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		u, err := km.Lock(context.Background(), "tenant-a")
		if err != nil {
			t.Errorf("Lock 2: %v", err)
			return
		}
		acquired.Store(true)
		u()
	}()

	time.Sleep(15 * time.Millisecond)
	if acquired.Load() {
		t.Fatal("second waiter acquired lock while first still held it")
	}
	unlock1()
	<-done
	if !acquired.Load() {
		t.Fatal("second waiter never acquired lock after unlock")
	}
	if got := km.Size(); got != 0 {
		t.Fatalf("KeyedMutex.Size() = %d, want 0 (memory leak)", got)
	}
}
