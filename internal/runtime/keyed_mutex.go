package runtime

import (
	"context"
	"sync"
)

type keyLockEntry struct {
	ch   chan struct{}
	refs int
}

type KeyedMutex struct {
	mu      sync.Mutex
	entries map[string]*keyLockEntry
}

func NewKeyedMutex() *KeyedMutex {
	return &KeyedMutex{entries: make(map[string]*keyLockEntry)}
}

func (k *KeyedMutex) Lock(ctx context.Context, key string) (func(), error) {
	k.mu.Lock()
	e, ok := k.entries[key]
	if !ok {
		e = &keyLockEntry{ch: make(chan struct{}, 1)}
		k.entries[key] = e
	}
	e.refs++
	k.mu.Unlock()

	select {
	case e.ch <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-e.ch
				k.releaseRef(key, e)
			})
		}, nil
	case <-ctx.Done():
		k.releaseRef(key, e)
		return nil, ctx.Err()
	}
}

func (k *KeyedMutex) releaseRef(key string, e *keyLockEntry) {
	k.mu.Lock()
	e.refs--
	if e.refs == 0 && k.entries[key] == e {
		delete(k.entries, key)
	}
	k.mu.Unlock()
}

func (k *KeyedMutex) Size() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.entries)
}
