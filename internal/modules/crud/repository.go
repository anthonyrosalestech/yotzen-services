package crud

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anthonyrosalestech/yotzen-services/internal/platform/database"
	"github.com/anthonyrosalestech/yotzen-services/internal/platform/httpserver"
)

type Column struct {
	Name     string
	DataType string
	IsText   bool
}

type Repository struct {
	db      *database.DB
	columns sync.Map
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) columnsFor(ctx context.Context, resource Resource) ([]Column, error) {
	key := resource.QualifiedName()
	if cached, ok := r.columns.Load(key); ok {
		return cached.([]Column), nil
	}

	rows, err := r.db.Pool.Query(ctx, `
		SELECT column_name, data_type
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position`, resource.Schema, resource.Table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns := make([]Column, 0)
	for rows.Next() {
		var column Column
		if err := rows.Scan(&column.Name, &column.DataType); err != nil {
			return nil, err
		}
		column.IsText = strings.Contains(column.DataType, "char") ||
			column.DataType == "text" || column.DataType == "citext"
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(columns, func(i, j int) bool { return columns[i].Name < columns[j].Name })
	r.columns.Store(key, columns)
	return columns, nil
}

func (r *Repository) withTenant(ctx context.Context, tenantID *uuid.UUID) (pgx.Tx, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if tenantID != nil {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.current_tenant_id', $1, true)`, tenantID.String()); err != nil {
			_ = tx.Rollback(ctx)
			return nil, err
		}
	}
	if userID, ok := httpserver.UserIDFromContext(ctx); ok {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.current_user_id', $1, true)`, userID.String()); err != nil {
			_ = tx.Rollback(ctx)
			return nil, err
		}
	}
	return tx, nil
}

func (r *Repository) validateColumns(ctx context.Context, resource Resource, payload map[string]any) ([]Column, error) {
	columns, err := r.columnsFor(ctx, resource)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]Column, len(columns))
	for _, column := range columns {
		allowed[column.Name] = column
	}
	for key := range payload {
		if _, ok := allowed[key]; !ok {
			return nil, fmt.Errorf("unknown field %q", key)
		}
	}
	return columns, nil
}

func encodeValues(payload map[string]any) map[string]any {
	encoded := make(map[string]any, len(payload))
	for key, value := range payload {
		switch typed := value.(type) {
		case map[string]any, []any:
			raw, err := json.Marshal(typed)
			if err == nil {
				encoded[key] = string(raw)
				continue
			}
		}
		encoded[key] = value
	}
	return encoded
}

func (r *Repository) List(ctx context.Context, resource Resource, tenantID *uuid.UUID, limit, offset int, query string) ([]map[string]any, int, error) {
	tx, err := r.withTenant(ctx, tenantID)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	columns, err := r.columnsFor(ctx, resource)
	if err != nil {
		return nil, 0, err
	}
	qualified := resource.QualifiedName()
	conditions := make([]string, 0)
	args := make([]any, 0)

	if tenantID != nil && resource.TenantScoped {
		args = append(args, tenantID)
		conditions = append(conditions, "tenant_id = $"+strconv.Itoa(len(args)))
	}
	if resource.SoftDelete {
		conditions = append(conditions, "deleted_at IS NULL")
	}
	if query != "" {
		textColumns := make([]string, 0)
		for _, column := range columns {
			if column.IsText {
				textColumns = append(textColumns, fmt.Sprintf("%s::text ILIKE $%d", pgx.Identifier{column.Name}.Sanitize(), len(args)+1))
			}
		}
		if len(textColumns) > 0 {
			args = append(args, "%"+query+"%")
			conditions = append(conditions, "("+strings.Join(textColumns, " OR ")+")")
		}
	}

	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM "+qualified+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	sql := fmt.Sprintf("SELECT to_jsonb(t) FROM %s t%s ORDER BY created_at DESC LIMIT $%d OFFSET $%d", qualified, where, len(args)-1, len(args))
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		item := make(map[string]any)
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *Repository) Get(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID) (map[string]any, error) {
	tx, err := r.withTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	conditions := []string{"id = $1"}
	args := []any{id}
	if tenantID != nil && resource.TenantScoped {
		args = append(args, tenantID)
		conditions = append(conditions, "tenant_id = $2")
	}
	if resource.SoftDelete {
		conditions = append(conditions, "deleted_at IS NULL")
	}
	sql := fmt.Sprintf("SELECT to_jsonb(t) FROM %s t WHERE %s", resource.QualifiedName(), strings.Join(conditions, " AND "))
	var raw json.RawMessage
	if err := tx.QueryRow(ctx, sql, args...).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, pgx.ErrNoRows
		}
		return nil, err
	}
	item := make(map[string]any)
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, resource Resource, tenantID *uuid.UUID, payload map[string]any) (map[string]any, error) {
	if tenantID != nil && resource.TenantScoped {
		payload["tenant_id"] = tenantID.String()
	}
	columns, err := r.validateColumns(ctx, resource, payload)
	if err != nil {
		return nil, err
	}
	_ = columns

	encoded := encodeValues(payload)
	keys := make([]string, 0, len(encoded))
	for key := range encoded {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	tx, err := r.withTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	placeholders := make([]string, len(keys))
	orderedValues := make([]any, len(keys))
	for i, key := range keys {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		orderedValues[i] = encoded[key]
		keys[i] = pgx.Identifier{key}.Sanitize()
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) RETURNING to_jsonb(%s)", resource.QualifiedName(), strings.Join(keys, ", "), strings.Join(placeholders, ", "), pgx.Identifier{resource.Table}.Sanitize())
	var raw json.RawMessage
	if err := tx.QueryRow(ctx, sql, orderedValues...).Scan(&raw); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	item := make(map[string]any)
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID, payload map[string]any) (map[string]any, error) {
	delete(payload, "id")
	delete(payload, "created_at")
	delete(payload, "updated_at")
	if _, err := r.validateColumns(ctx, resource, payload); err != nil {
		return nil, err
	}
	if len(payload) == 0 {
		return nil, fmt.Errorf("at least one field is required")
	}
	tx, err := r.withTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	encoded := encodeValues(payload)
	keys := make([]string, 0, len(encoded))
	for key := range encoded {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	values := make([]any, 0, len(keys)+2)
	assignments := make([]string, 0, len(keys))
	for _, key := range keys {
		values = append(values, encoded[key])
		assignments = append(assignments, fmt.Sprintf("%s = $%d", pgx.Identifier{key}.Sanitize(), len(values)))
	}
	values = append(values, id)
	idPlaceholder := len(values)
	conditions := []string{fmt.Sprintf("id = $%d", idPlaceholder)}
	if tenantID != nil && resource.TenantScoped {
		values = append(values, tenantID)
		conditions = append(conditions, fmt.Sprintf("tenant_id = $%d", len(values)))
	}
	sql := fmt.Sprintf("UPDATE %s SET %s WHERE %s RETURNING to_jsonb(%s)", resource.QualifiedName(), strings.Join(assignments, ", "), strings.Join(conditions, " AND "), pgx.Identifier{resource.Table}.Sanitize())
	var raw json.RawMessage
	if err := tx.QueryRow(ctx, sql, values...).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, pgx.ErrNoRows
		}
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	item := make(map[string]any)
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID) error {
	tx, err := r.withTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	values := []any{id}
	conditions := []string{"id = $1"}
	if tenantID != nil && resource.TenantScoped {
		values = append(values, tenantID)
		conditions = append(conditions, fmt.Sprintf("tenant_id = $%d", len(values)))
	}
	var sql string
	if resource.SoftDelete {
		sql = fmt.Sprintf("UPDATE %s SET deleted_at = CURRENT_TIMESTAMP WHERE %s", resource.QualifiedName(), strings.Join(conditions, " AND "))
	} else {
		sql = fmt.Sprintf("DELETE FROM %s WHERE %s", resource.QualifiedName(), strings.Join(conditions, " AND "))
	}
	tag, err := tx.Exec(ctx, sql, values...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}
