package runtime

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/luannt2002/eais/internal/config"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
	"go.yaml.in/yaml/v3"
)

func OpenStore(ctx context.Context, stderr io.Writer) (*pgstore.Store, bool) {
	return OpenStoreWithPool(ctx, config.PGConfig{}, stderr)
}

func OpenStoreWithPool(ctx context.Context, pgCfg config.PGConfig, stderr io.Writer) (*pgstore.Store, bool) {
	dsn := pgCfg.DSN
	if dsn == "" {
		_, dsn = pgstore.EnvDSN()
	}
	if dsn == "" {
		fmt.Fprintln(stderr, "thiếu EAIS_PG_DSN (vai ứng dụng eais_app; xem deploy/docker-compose.yml)")
		return nil, false
	}
	st, err := pgstore.OpenWithOptions(ctx, dsn, pgstore.PoolOptions{
		MaxConns:        pgCfg.MaxConns,
		MinConns:        pgCfg.MinConns,
		ConnMaxLifetime: pgCfg.ConnMaxLifetime,
		ConnMaxIdleTime: pgCfg.ConnMaxIdleTime,
	})
	if err != nil {
		fmt.Fprintln(stderr, "không mở được kho:", traces.Sanitize(err.Error()))
		return nil, false
	}
	if err := st.Ready(ctx); err != nil {
		st.Close()
		fmt.Fprintln(stderr, traces.Sanitize(err.Error()))
		return nil, false
	}
	return st, true
}

type WorldFile struct {
	ReferenceDate string `yaml:"reference_date"`
	Tenants       []struct {
		ID         string `yaml:"id"`
		Principals []struct {
			ID          string   `yaml:"id"`
			WorkspaceID string   `yaml:"workspace_id"`
			Kind        string   `yaml:"kind"`
			Role        string   `yaml:"role"`
			Permissions []string `yaml:"permissions"`
			EntityScope string   `yaml:"entity_scope"`
			DisplayName string   `yaml:"display_name"`
			Email       string   `yaml:"email"`
			Department  string   `yaml:"department"`
		} `yaml:"principals"`
	} `yaml:"tenants"`
}

func LoadWorld(path string) (WorldFile, error) {
	var w WorldFile
	b, err := os.ReadFile(path)
	if err != nil {
		return w, fmt.Errorf("world: %w", err)
	}
	if err := yaml.Unmarshal(b, &w); err != nil {
		return w, fmt.Errorf("world %s: %w", path, err)
	}
	return w, nil
}
