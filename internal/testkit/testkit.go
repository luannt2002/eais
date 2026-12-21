package testkit

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/luannt2002/eais/internal/packloader"
)

func RootDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "internal/testkit"
	}
	return filepath.Dir(file)
}

func PackDir() string {
	return filepath.Join(RootDir(), "pack")
}

func SeedEntitiesPath() string {
	return filepath.Join(RootDir(), "seed", "entities.json")
}

func SeedFourTierEntitiesPath() string {
	return filepath.Join(RootDir(), "seed", "entities-four-tier.json")
}

func SeedFactsPath() string {
	return filepath.Join(RootDir(), "seed", "facts.json")
}

func SeedLowTrustFactsPath() string {
	return filepath.Join(RootDir(), "seed", "facts-low-trust.json")
}

func WorldPath() string {
	return filepath.Join(RootDir(), "win", "world.json")
}

func LoadRuntime(t *testing.T) *packloader.Runtime {
	t.Helper()
	rt, err := packloader.Load(PackDir())
	if err != nil {
		t.Fatalf("load testkit runtime: %v", err)
	}
	return rt
}
