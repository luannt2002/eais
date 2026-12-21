package rag

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/intelligence/rag"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

var validPGIdent = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

type VectorHit struct {
	TextHash string
	Score    float64
}

type PgVectorBackend struct {
	Table string
	Dim   int
}

func (b PgVectorBackend) validatedTable() (string, error) {
	name := strings.TrimSpace(b.Table)
	if name == "" {
		return "eais_document_vectors_pgv", nil
	}
	if !validPGIdent.MatchString(name) {
		return "", fmt.Errorf("pgvector: invalid table identifier %q", b.Table)
	}
	return name, nil
}

func (b PgVectorBackend) SchemaSQL() (string, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return "", err
	}
	if b.Dim < 0 || b.Dim > 16000 {
		return "", fmt.Errorf("pgvector: invalid vector dimension %d", b.Dim)
	}
	vecType := "vector"
	indexSQL := ""
	if b.Dim > 0 {
		vecType = fmt.Sprintf("vector(%d)", b.Dim)
		indexSQL = fmt.Sprintf("\nCREATE INDEX IF NOT EXISTS idx_%s_hnsw ON %s USING hnsw (vec vector_cosine_ops);", tbl, tbl)
	}
	return fmt.Sprintf(`CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS %s (
  tenant_id text   NOT NULL CHECK (tenant_id <> ''),
  space     text   NOT NULL CHECK (space <> ''),
  text_hash text   NOT NULL CHECK (text_hash ~ '^[0-9a-f]{64}$'),
  vec       %s NOT NULL,
  PRIMARY KEY (tenant_id, space, text_hash)
);%s
ALTER TABLE %s ENABLE ROW LEVEL SECURITY;
ALTER TABLE %s FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON %s;
CREATE POLICY tenant_isolation ON %s
  USING (tenant_id = current_setting('eais.tenant_id', true))
  WITH CHECK (tenant_id = current_setting('eais.tenant_id', true));
GRANT SELECT, INSERT, DELETE ON %s TO eais_app;`, tbl, vecType, indexSQL, tbl, tbl, tbl, tbl, tbl), nil
}

func FormatVectorLiteralChecked(vec []float32) (string, error) {
	if len(vec) == 0 {
		return "", fmt.Errorf("pgvector: empty vector")
	}
	for i, v := range vec {
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("pgvector: non-finite element at index %d", i)
		}
	}
	return FormatVectorLiteral(vec), nil
}

func FormatVectorLiteral(vec []float32) string {
	if len(vec) == 0 {
		return "[]"
	}
	buf := make([]byte, 0, len(vec)*12+2)
	buf = append(buf, '[')
	for i, v := range vec {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendFloat(buf, float64(v), 'g', -1, 32)
	}
	buf = append(buf, ']')
	return string(buf)
}

func ParseVectorLiteral(raw string) ([]float32, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return nil, fmt.Errorf("pgvector: invalid literal %q", raw)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil, nil
	}
	n := strings.Count(inner, ",") + 1
	out := make([]float32, n)
	rem := inner
	for i := range n {
		part := rem
		if idx := strings.IndexByte(rem, ','); idx >= 0 {
			part = rem[:idx]
			rem = rem[idx+1:]
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 32)
		if err != nil {
			return nil, fmt.Errorf("pgvector: element %d: %w", i, err)
		}
		out[i] = float32(v)
	}
	return out, nil
}

func (b PgVectorBackend) Mark(ctx context.Context, tx pgx.Tx, space string) (string, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return "", err
	}
	var vm string
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT $1 || ':' || coalesce(string_agg(DISTINCT xmin::text COLLATE "C", ',' ORDER BY xmin::text COLLATE "C"), '') || '/' || count(*)
		FROM %s WHERE space = $1`, tbl), space).Scan(&vm)
	return vm, err
}

func (b PgVectorBackend) ExistingHashes(ctx context.Context, tx pgx.Tx, space string) (map[string]bool, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT text_hash FROM %s WHERE space = $1", tbl), space)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		have[h] = true
	}
	return have, rows.Err()
}

func (b PgVectorBackend) Load(ctx context.Context, tx pgx.Tx, space string) (map[string][]float32, []string, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return nil, nil, err
	}
	q := fmt.Sprintf("SELECT text_hash, vec::text, xmin::text FROM %s WHERE space = $1", tbl)
	rows, err := tx.Query(ctx, q, space)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := map[string][]float32{}
	var xmins []string
	for rows.Next() {
		var h, rawVec, x string
		if err := rows.Scan(&h, &rawVec, &x); err != nil {
			return nil, nil, err
		}
		v, err := ParseVectorLiteral(rawVec)
		if err != nil {
			return nil, nil, err
		}
		out[h] = v
		xmins = append(xmins, x)
	}
	return out, xmins, rows.Err()
}

func (b PgVectorBackend) Upsert(ctx context.Context, tx pgx.Tx, tenant contracts.TenantID, space string, records []VectorRecord) error {
	tbl, err := b.validatedTable()
	if err != nil {
		return err
	}
	q := fmt.Sprintf("INSERT INTO %s (tenant_id, space, text_hash, vec) VALUES ($1, $2, $3, $4::vector) ON CONFLICT DO NOTHING", tbl)
	batch := &pgx.Batch{}
	for _, r := range records {
		lit, err := FormatVectorLiteralChecked(r.Vector)
		if err != nil {
			return err
		}
		batch.Queue(q, string(tenant), space, r.TextHash, lit)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func (b PgVectorBackend) PruneUnused(ctx context.Context, tx pgx.Tx, tenant contracts.TenantID, space string, keepHashes []string) (int, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return 0, err
	}
	q := fmt.Sprintf("DELETE FROM %s WHERE space = $1 AND NOT (text_hash = ANY($2)) AND tenant_id = $3", tbl)
	tag, err := tx.Exec(ctx, q, space, keepHashes, string(tenant))
	return int(tag.RowsAffected()), err
}

func (b PgVectorBackend) PruneOtherSpaces(ctx context.Context, tx pgx.Tx, tenant contracts.TenantID, keepSpace string) (int, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return 0, err
	}
	q := fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1 AND space <> $2", tbl)
	tag, err := tx.Exec(ctx, q, string(tenant), keepSpace)
	return int(tag.RowsAffected()), err
}

func (b PgVectorBackend) SearchTopK(ctx context.Context, tx pgx.Tx, space string, queryVec []float32, limit int) ([]VectorHit, error) {
	tbl, err := b.validatedTable()
	if err != nil {
		return nil, err
	}
	lit, err := FormatVectorLiteralChecked(queryVec)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 10
	}
	q := fmt.Sprintf("SELECT text_hash, 1 - (vec <=> $2::vector) AS score FROM %s WHERE space = $1 ORDER BY vec <=> $2::vector LIMIT $3", tbl)
	rows, err := tx.Query(ctx, q, space, lit, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []VectorHit
	for rows.Next() {
		var h VectorHit
		if err := rows.Scan(&h.TextHash, &h.Score); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

func (s *RAGRepo) SearchVectorsTopK(ctx context.Context, tenantID contracts.TenantID, space string, queryVec []float32, k int) ([]VectorHit, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" {
		return nil, fmt.Errorf("pgstore: tenant_id is required")
	}
	backend, ok := s.VectorBackend.(PgVectorBackend)
	if !ok {
		return nil, fmt.Errorf("pgstore: pgvector backend is not active")
	}
	var hits []VectorHit
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		hits, err = backend.SearchTopK(ctx, tx, space, queryVec, k)
		return err
	})
	return hits, err
}

type pgVectorSearcher struct {
	store    *RAGRepo
	tenantID contracts.TenantID
	space    string
}

func (p pgVectorSearcher) SearchTopK(ctx context.Context, queryVec []float32, k int) (map[string]float64, error) {
	hits, err := p.store.SearchVectorsTopK(ctx, p.tenantID, p.space, queryVec, k)
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(hits))
	for _, h := range hits {
		out[h.TextHash] = h.Score
	}
	return out, nil
}

func (s *RAGRepo) NewVectorSearcher(tenantID contracts.TenantID, space string) rag.VectorSearcher {
	if s == nil {
		return nil
	}
	if _, ok := s.VectorBackend.(PgVectorBackend); !ok {
		return nil
	}
	return pgVectorSearcher{store: s, tenantID: tenantID, space: space}
}
