package sqlagent

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/execution/dataguard"
)

type GenericMetadataMapping struct {
	ModulesTable       string
	FieldsTable        string
	PicklistTable      string
	RelationshipsTable string
	JSONBagColumn      string
}

func DefaultGenericMetadataMapping() GenericMetadataMapping {
	return GenericMetadataMapping{
		ModulesTable:       "modules",
		FieldsTable:        "fields",
		PicklistTable:      "picklist_values",
		RelationshipsTable: "module_relationships",
		JSONBagColumn:      "customFields",
	}
}

type PostgresGenericMetadataSource struct {
	DSN     string
	Mapping GenericMetadataMapping
}

func (s PostgresGenericMetadataSource) LoadGenericMetadata(ctx context.Context) (dataguard.GenericMetadataSnapshot, error) {
	if strings.TrimSpace(s.DSN) == "" {
		return dataguard.GenericMetadataSnapshot{}, fmt.Errorf("pgstore: metadata source DSN is empty")
	}
	m := normalizeMetadataMapping(s.Mapping)
	conn, err := pgtx.ConnectSafeReadOnly(ctx, s.DSN)
	if err != nil {
		return dataguard.GenericMetadataSnapshot{}, err
	}
	defer func() { _ = conn.Close(ctx) }()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return dataguard.GenericMetadataSnapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	modIDToCode, modules, err := loadModulesMeta(ctx, tx, m.ModulesTable)
	if err != nil {
		return dataguard.GenericMetadataSnapshot{}, err
	}
	picklists, _ := loadPicklistsMeta(ctx, tx, m.PicklistTable)
	if err := attachFieldsMeta(ctx, tx, m.FieldsTable, m.JSONBagColumn, modIDToCode, modules, picklists); err != nil {
		return dataguard.GenericMetadataSnapshot{}, err
	}
	rels, _ := loadRelationsMeta(ctx, tx, m.RelationshipsTable, modIDToCode)

	out := make([]dataguard.GenericModuleDef, 0, len(modules))
	for _, mod := range modules {
		out = append(out, *mod)
	}
	return dataguard.GenericMetadataSnapshot{Modules: out, Relations: rels}, nil
}

func normalizeMetadataMapping(in GenericMetadataMapping) GenericMetadataMapping {
	def := DefaultGenericMetadataMapping()
	if strings.TrimSpace(in.ModulesTable) == "" {
		in.ModulesTable = def.ModulesTable
	}
	if strings.TrimSpace(in.FieldsTable) == "" {
		in.FieldsTable = def.FieldsTable
	}
	if strings.TrimSpace(in.PicklistTable) == "" {
		in.PicklistTable = def.PicklistTable
	}
	if strings.TrimSpace(in.RelationshipsTable) == "" {
		in.RelationshipsTable = def.RelationshipsTable
	}
	if strings.TrimSpace(in.JSONBagColumn) == "" {
		in.JSONBagColumn = def.JSONBagColumn
	}
	return in
}

func quoteIdentSimple(ident string) string {
	return `"` + strings.ReplaceAll(strings.TrimSpace(ident), `"`, `""`) + `"`
}

func loadModulesMeta(ctx context.Context, tx pgx.Tx, table string) (map[string]string, map[string]*dataguard.GenericModuleDef, error) {
	q := fmt.Sprintf(`SELECT id::text, name, COALESCE(label, name), COALESCE("tableName", name), COALESCE(description, '') FROM %s WHERE COALESCE("isActive", true) = true ORDER BY name`, quoteIdentSimple(table))
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	idToCode := make(map[string]string)
	byCode := make(map[string]*dataguard.GenericModuleDef)
	for rows.Next() {
		var id, name, label, tbl, desc string
		if err := rows.Scan(&id, &name, &label, &tbl, &desc); err != nil {
			return nil, nil, err
		}
		idToCode[id] = name
		byCode[name] = &dataguard.GenericModuleDef{
			Code:          name,
			Label:         label,
			PhysicalTable: tbl,
			Description:   desc,
		}
	}
	return idToCode, byCode, rows.Err()
}

func loadPicklistsMeta(ctx context.Context, tx pgx.Tx, table string) (map[string][]dataguard.PicklistOption, error) {
	q := fmt.Sprintf(`SELECT "fieldId"::text, value, COALESCE(label, value) FROM %s WHERE COALESCE("isActive", true) = true ORDER BY sequence, value`, quoteIdentSimple(table))
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]dataguard.PicklistOption)
	for rows.Next() {
		var fid, val, lbl string
		if err := rows.Scan(&fid, &val, &lbl); err != nil {
			return nil, err
		}
		out[fid] = append(out[fid], dataguard.PicklistOption{Value: val, Label: lbl})
	}
	return out, rows.Err()
}

func attachFieldsMeta(
	ctx context.Context,
	tx pgx.Tx,
	table, jsonBag string,
	modIDToCode map[string]string,
	modules map[string]*dataguard.GenericModuleDef,
	picklists map[string][]dataguard.PicklistOption,
) error {
	q := fmt.Sprintf(`SELECT id::text, "moduleId"::text, name, COALESCE(label, name), COALESCE("columnName", name), "dataType"::text, COALESCE("isCustom", false) FROM %s WHERE COALESCE("isVisible", true) = true ORDER BY sequence, name`, quoteIdentSimple(table))
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var fid, mid, name, label, colName, dataType string
		var isCustom bool
		if err := rows.Scan(&fid, &mid, &name, &label, &colName, &dataType, &isCustom); err != nil {
			return err
		}
		code, ok := modIDToCode[mid]
		if !ok {
			continue
		}
		mod := modules[code]
		if mod == nil {
			continue
		}
		storage := dataguard.StorageColumn
		jsonCol := ""
		jsonKey := ""
		if isCustom {
			storage = dataguard.StorageJSONB
			jsonCol = jsonBag
			jsonKey = colName
		}
		mod.Fields = append(mod.Fields, dataguard.GenericFieldDef{
			Code:       name,
			Label:      label,
			DataType:   dataType,
			Storage:    storage,
			ColumnName: colName,
			JSONColumn: jsonCol,
			JSONKey:    jsonKey,
			Picklist:   picklists[fid],
		})
	}
	return rows.Err()
}

func loadRelationsMeta(ctx context.Context, tx pgx.Tx, table string, modIDToCode map[string]string) ([]dataguard.LogicalRelation, error) {
	q := fmt.Sprintf(`SELECT "sourceModuleId"::text, "targetModuleId"::text, "relationType"::text FROM %s WHERE COALESCE("isActive", true) = true`, quoteIdentSimple(table))
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rels []dataguard.LogicalRelation
	for rows.Next() {
		var srcID, dstID, kind string
		if err := rows.Scan(&srcID, &dstID, &kind); err != nil {
			return nil, err
		}
		srcCode, ok1 := modIDToCode[srcID]
		dstCode, ok2 := modIDToCode[dstID]
		if ok1 && ok2 {
			rels = append(rels, dataguard.LogicalRelation{
				FromTable: srcCode,
				FromField: "id",
				ToTable:   dstCode,
				ToField:   "id",
				Kind:      kind,
			})
		}
	}
	return rels, rows.Err()
}
