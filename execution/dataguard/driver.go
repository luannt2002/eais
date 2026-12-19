package dataguard

import (
	"context"
	"time"
)

type EngineKind string

const (
	EnginePostgres EngineKind = "postgres"
	EngineMySQL    EngineKind = "mysql"
	EngineMongoDB  EngineKind = "mongodb"
)

var validEngines = map[EngineKind]struct{}{
	EnginePostgres: {},
	EngineMySQL:    {},
	EngineMongoDB:  {},
}

func (e EngineKind) Valid() bool {
	_, ok := validEngines[e]
	return ok
}

type StorageKind string

const (
	StorageColumn   StorageKind = "column"
	StorageJSONB    StorageKind = "jsonb"
	StorageEAV      StorageKind = "eav"
	StorageDocument StorageKind = "document"
)

type PicklistOption struct {
	Value   string
	Label   string
	Aliases []string
}

type LogicalField struct {
	Name         string
	DataType     string
	Storage      StorageKind
	PhysicalPath string
	Sensitive    bool
	Nullable     bool
	Description  string
	Picklist     []PicklistOption
}

type LogicalRelation struct {
	FromTable string
	FromField string
	ToTable   string
	ToField   string
	Kind      string
}

type LogicalTable struct {
	Name                string
	PhysicalTable       string
	DiscriminatorColumn string
	DiscriminatorValue  string
	Description         string
	Fields              []LogicalField
}

type LogicalSchema struct {
	Engine    EngineKind
	Tables    []LogicalTable
	Relations []LogicalRelation
}

type ScopeFilter struct {
	Column string
	Value  string
}

type QueryPolicy struct {
	BlockedTables      map[string]struct{}
	SensitiveByTable   map[string][]string
	DefaultLimit       int
	MaxLimit           int
	MandatoryRowScopes []ScopeFilter
}

type GuardResult struct {
	Allowed         bool
	NormalizedQuery string
	Tables          []string
	HasStar         bool
	Reason          string
}

type QueryLimits struct {
	Timeout  time.Duration
	MaxRows  int
	RowLimit int
}

type DryRunResult struct {
	Valid   bool
	Plan    string
	Message string
}

type ExecutionResult struct {
	Rows      []map[string]any
	RowCount  int
	Truncated bool
	Duration  time.Duration
}

type MetadataAdapter interface {
	LoadSchema(ctx context.Context, allowedTables []string) (LogicalSchema, error)
}

type QueryEngineDriver interface {
	Engine() EngineKind
	Introspect(ctx context.Context, adapter MetadataAdapter, allowedTables []string) (LogicalSchema, error)
	ValidateQuery(rawQuery string, policy QueryPolicy) (GuardResult, error)
	EnforceRowScope(rawQuery string, filters []ScopeFilter) (string, error)
	DryRun(ctx context.Context, query string) (DryRunResult, error)
	ExecuteReadOnly(ctx context.Context, query string, limits QueryLimits) (ExecutionResult, error)
}
