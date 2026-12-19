package dataguard

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var (
	ErrNilDriver       = errors.New("dataguard: driver is nil")
	ErrInvalidEngine   = errors.New("dataguard: invalid engine kind")
	ErrDuplicateDriver = errors.New("dataguard: driver already registered")
	ErrUnknownDriver   = errors.New("dataguard: driver not registered")
)

type DriverRegistry struct {
	mu      sync.RWMutex
	drivers map[EngineKind]QueryEngineDriver
}

func NewDriverRegistry() *DriverRegistry {
	return &DriverRegistry{
		drivers: make(map[EngineKind]QueryEngineDriver),
	}
}

func (r *DriverRegistry) Register(driver QueryEngineDriver) error {
	if driver == nil {
		return ErrNilDriver
	}
	engine := driver.Engine()
	if !engine.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidEngine, engine)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.drivers[engine]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateDriver, engine)
	}
	r.drivers[engine] = driver
	return nil
}

func (r *DriverRegistry) Get(engine EngineKind) (QueryEngineDriver, error) {
	if !engine.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidEngine, engine)
	}
	r.mu.RLock()
	driver, ok := r.drivers[engine]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownDriver, engine)
	}
	return driver, nil
}

func (r *DriverRegistry) Engines() []EngineKind {
	r.mu.RLock()
	out := make([]EngineKind, 0, len(r.drivers))
	for engine := range r.drivers {
		out = append(out, engine)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
