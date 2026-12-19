package dataguard

import (
	"context"
	"fmt"
	"strings"
)

type GenericFieldDef struct {
	Code        string
	Label       string
	DataType    string
	Storage     StorageKind
	JSONColumn  string
	JSONKey     string
	ColumnName  string
	Sensitive   bool
	Nullable    bool
	Description string
	Picklist    []PicklistOption
}

type GenericModuleDef struct {
	Code                string
	Label               string
	PhysicalTable       string
	DiscriminatorColumn string
	DiscriminatorValue  string
	Description         string
	Fields              []GenericFieldDef
}

type GenericMetadataSnapshot struct {
	Modules   []GenericModuleDef
	Relations []LogicalRelation
}

type GenericMetadataSource interface {
	LoadGenericMetadata(ctx context.Context) (GenericMetadataSnapshot, error)
}

type GenericMetadataAdapter struct {
	engine EngineKind
	source GenericMetadataSource
}

func NewGenericMetadataAdapter(engine EngineKind, source GenericMetadataSource) (*GenericMetadataAdapter, error) {
	if !engine.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidEngine, engine)
	}
	if source == nil {
		return nil, fmt.Errorf("dataguard: generic metadata source is nil")
	}
	return &GenericMetadataAdapter{engine: engine, source: source}, nil
}

func (a *GenericMetadataAdapter) LoadSchema(ctx context.Context, allowedTables []string) (LogicalSchema, error) {
	snap, err := a.source.LoadGenericMetadata(ctx)
	if err != nil {
		return LogicalSchema{}, err
	}
	allowed := make(map[string]struct{}, len(allowedTables))
	for _, t := range allowedTables {
		key := strings.ToLower(strings.TrimSpace(t))
		if key != "" {
			allowed[key] = struct{}{}
		}
	}

	tables := make([]LogicalTable, 0, len(snap.Modules))
	included := make(map[string]struct{}, len(snap.Modules))
	for _, mod := range snap.Modules {
		code := strings.TrimSpace(mod.Code)
		if code == "" {
			continue
		}
		if len(allowed) > 0 {
			_, okCode := allowed[strings.ToLower(code)]
			_, okPhys := allowed[strings.ToLower(strings.TrimSpace(mod.PhysicalTable))]
			if !okCode && !okPhys {
				continue
			}
		}
		fields := make([]LogicalField, 0, len(mod.Fields))
		for _, f := range mod.Fields {
			name := strings.TrimSpace(f.Code)
			if name == "" {
				continue
			}
			storage := normalizeStorageKind(a.engine, f.Storage)
			path, err := CompilePhysicalPath(a.engine, storage, f)
			if err != nil {
				return LogicalSchema{}, fmt.Errorf("module %s field %s: %w", code, name, err)
			}
			desc := strings.TrimSpace(f.Description)
			if desc == "" {
				desc = strings.TrimSpace(f.Label)
			}
			fields = append(fields, LogicalField{
				Name:         name,
				DataType:     normalizeFieldType(f.DataType),
				Storage:      storage,
				PhysicalPath: path,
				Sensitive:    f.Sensitive,
				Nullable:     f.Nullable,
				Description:  desc,
				Picklist:     f.Picklist,
			})
		}
		phys := strings.TrimSpace(mod.PhysicalTable)
		if phys == "" {
			phys = code
		}
		desc := strings.TrimSpace(mod.Description)
		if desc == "" {
			desc = strings.TrimSpace(mod.Label)
		}
		tables = append(tables, LogicalTable{
			Name:                code,
			PhysicalTable:       phys,
			DiscriminatorColumn: strings.TrimSpace(mod.DiscriminatorColumn),
			DiscriminatorValue:  strings.TrimSpace(mod.DiscriminatorValue),
			Description:         desc,
			Fields:              fields,
		})
		included[strings.ToLower(code)] = struct{}{}
	}

	rels := make([]LogicalRelation, 0, len(snap.Relations))
	for _, r := range snap.Relations {
		_, fromOK := included[strings.ToLower(strings.TrimSpace(r.FromTable))]
		_, toOK := included[strings.ToLower(strings.TrimSpace(r.ToTable))]
		if fromOK && toOK {
			rels = append(rels, r)
		}
	}

	return LogicalSchema{
		Engine:    a.engine,
		Tables:    tables,
		Relations: rels,
	}, nil
}

func normalizeStorageKind(engine EngineKind, s StorageKind) StorageKind {
	switch s {
	case StorageColumn, StorageJSONB, StorageEAV, StorageDocument:
		return s
	default:
		if engine == EngineMongoDB {
			return StorageDocument
		}
		return StorageColumn
	}
}

func normalizeFieldType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "int", "integer", "bigint", "smallint":
		return "integer"
	case "numeric", "decimal", "money", "currency", "float", "double", "number":
		return "numeric"
	case "bool", "boolean":
		return "boolean"
	case "date":
		return "date"
	case "timestamp", "timestamptz", "datetime":
		return "timestamp"
	default:
		return "text"
	}
}

func isSafeIdent(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

func CompilePhysicalPath(engine EngineKind, storage StorageKind, f GenericFieldDef) (string, error) {
	col := strings.TrimSpace(f.ColumnName)
	if col == "" {
		col = strings.TrimSpace(f.Code)
	}
	jsonCol := strings.TrimSpace(f.JSONColumn)
	if jsonCol == "" {
		jsonCol = "data"
	}
	jsonKey := strings.TrimSpace(f.JSONKey)
	if jsonKey == "" {
		jsonKey = strings.TrimSpace(f.Code)
	}
	dt := normalizeFieldType(f.DataType)

	switch storage {
	case StorageColumn:
		if !isSafeIdent(col) {
			return "", fmt.Errorf("unsafe column identifier %q", col)
		}
		return col, nil
	case StorageDocument:
		if !isSafeIdent(jsonCol) || !isSafeIdent(jsonKey) {
			return "", fmt.Errorf("unsafe document path %q.%q", jsonCol, jsonKey)
		}
		if jsonCol == "." || jsonCol == "$" {
			return jsonKey, nil
		}
		return jsonCol + "." + jsonKey, nil
	case StorageEAV:
		if !isSafeIdent(jsonKey) {
			return "", fmt.Errorf("unsafe eav key %q", jsonKey)
		}
		return "eav:" + jsonKey, nil
	case StorageJSONB:
		if !isSafeIdent(jsonCol) || !isSafeIdent(jsonKey) {
			return "", fmt.Errorf("unsafe json path %q/%q", jsonCol, jsonKey)
		}
		switch engine {
		case EnginePostgres:
			base := fmt.Sprintf("(%s->>'%s')", jsonCol, jsonKey)
			switch dt {
			case "numeric":
				return base + "::numeric", nil
			case "integer":
				return base + "::bigint", nil
			case "boolean":
				return base + "::boolean", nil
			case "date":
				return base + "::date", nil
			case "timestamp":
				return base + "::timestamptz", nil
			default:
				return base, nil
			}
		case EngineMySQL:
			base := fmt.Sprintf("JSON_UNQUOTE(JSON_EXTRACT(%s, '$.%s'))", jsonCol, jsonKey)
			switch dt {
			case "numeric":
				return fmt.Sprintf("CAST(%s AS DECIMAL(18,4))", base), nil
			case "integer":
				return fmt.Sprintf("CAST(%s AS SIGNED)", base), nil
			case "date":
				return fmt.Sprintf("CAST(%s AS DATE)", base), nil
			case "timestamp":
				return fmt.Sprintf("CAST(%s AS DATETIME)", base), nil
			default:
				return base, nil
			}
		case EngineMongoDB:
			return jsonCol + "." + jsonKey, nil
		default:
			return "", fmt.Errorf("%w: %q", ErrInvalidEngine, engine)
		}
	default:
		return "", fmt.Errorf("unsupported storage kind %q", storage)
	}
}
