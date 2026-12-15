package eais_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "gates: getwd: %v\n", err)
		os.Exit(1)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if err := os.Chdir(dir); err != nil {
				fmt.Fprintf(os.Stderr, "gates: chdir %s: %v\n", dir, err)
				os.Exit(1)
			}
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			fmt.Fprintln(os.Stderr, "gates: go.mod not found")
			os.Exit(1)
		}
		dir = parent
	}
	os.Exit(m.Run())
}
