package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

// indexPrefix names the indexes that serve an access pattern. Only those are dropped when a pattern goes.
const indexPrefix = "umlaut_"

// nameOK is the shape of a type, pattern or field name. Names reach SQL text (index definitions and JSON
// paths), so only names of this shape are used; the schema loader already enforces it for patterns.
var nameOK = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// expr is a fragment of SQL with the arguments its placeholders take, in order.
type expr struct {
	sql  string
	args []any
}

func t(s string) expr { return expr{sql: s} }

// v is a bound value.
func v(x any) expr { return expr{sql: "?", args: []any{x}} }

// join concatenates fragments, with spaces between them.
func join(parts ...expr) expr {
	var out expr
	for i, p := range parts {
		if i > 0 {
			out.sql += " "
		}
		out.sql += p.sql
		out.args = append(out.args, p.args...)
	}
	return out
}

// field reads one stored field as SQLite compares it. The path is written into the SQL text, not bound:
// an index on the expression only matches the same text. The name is checked, so it cannot inject SQL.
func field(name string) (expr, error) {
	if !nameOK.MatchString(name) {
		return expr{}, fmt.Errorf("field name %q cannot be read by a pattern", name)
	}
	return t("json_extract(data, '$." + name + "')"), nil
}

// orderKey is the expression a list is ordered by: the ID, or a stored field.
func orderKey(sortField string) (expr, error) {
	if sortField == "id" {
		return t("id"), nil
	}
	return field(sortField)
}

// sqlValue converts a field value to the form SQLite holds: a JSON boolean reads back as 1 or 0.
func sqlValue(x any) any {
	if b, ok := x.(bool); ok {
		if b {
			return 1
		}
		return 0
	}
	return x
}

// keyset says which rows come strictly after the cursor position of after, in the order of the match.
func keyset(key expr, after content.Record, sortField string, desc bool) expr {
	val := content.OrderValue(after, sortField)
	if val == nil {
		// Nulls sort first in ascending order and last in descending order, as the service orders them.
		if desc {
			return join(t("("), key, t("IS NULL AND id <"), v(after.ID), t(")"))
		}
		return join(t("(("), key, t("IS NULL AND id >"), v(after.ID), t(") OR"), key, t("IS NOT NULL)"))
	}
	val = sqlValue(val)
	if desc {
		return join(t("("), key, t("<"), v(val), t("OR ("), key, t("="), v(val), t("AND id <"), v(after.ID),
			t(") OR"), key, t("IS NULL)"))
	}
	return join(t("("), key, t(">"), v(val), t("OR ("), key, t("="), v(val), t("AND id >"), v(after.ID), t("))"))
}

// buildMatch returns the SELECT that answers a match. Every value is bound; only checked names reach the text.
func buildMatch(typ string, m content.Match) (expr, error) {
	if !nameOK.MatchString(typ) {
		return expr{}, fmt.Errorf("type name %q cannot be read by a pattern", typ)
	}
	key, err := orderKey(m.SortField)
	if err != nil {
		return expr{}, err
	}
	conds := []expr{join(t("type ="), v(typ))}
	if m.PublicOnly {
		conds = append(conds, t("published = 1"))
	}
	if m.SkipDeleted {
		conds = append(conds, t("deleted_at IS NULL"))
	}
	if m.ID != "" {
		conds = append(conds, join(t("id ="), v(m.ID)))
	}
	if m.OwnedBy != "" {
		conds = append(conds, join(t("created_by ="), v(m.OwnedBy)))
	}
	names := make([]string, 0, len(m.Equal))
	for name := range m.Equal {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		f, err := field(name)
		if err != nil {
			return expr{}, err
		}
		conds = append(conds, join(f, t("="), v(sqlValue(m.Equal[name]))))
	}
	if m.After != nil {
		conds = append(conds, keyset(key, *m.After, m.SortField, m.Desc))
	}
	dir := "ASC"
	if m.Desc {
		dir = "DESC"
	}
	var where expr
	for i, c := range conds {
		if i > 0 {
			where = join(where, t("AND"))
		}
		where = join(where, t("("), c, t(")"))
	}
	// The ID breaks ties. Ordering by the ID alone must not repeat it: the planner then stops using the index.
	order := join(t("ORDER BY"), key, t(dir))
	if m.SortField != "id" {
		order = join(order, t(", id"), t(dir))
	}
	return join(t("SELECT id, published, data, created_by, live, first_published_at, last_published_at, deleted_at, translations, live_translations, updated_at, updated_by, review, schedule FROM records WHERE"), where,
		order, t("LIMIT"), v(m.Limit)), nil
}

// ListMatching answers a pattern read from the table, in the order and page the match asks for.
func (s *Store) ListMatching(ctx context.Context, typ string, m content.Match) ([]content.Record, error) {
	q, err := buildMatch(typ, m)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, q.sql, q.args...)
	if err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	return scanRecords(rows, typ)
}

// EnsureIndexes makes sure every declared access pattern has the index it reads through, and drops the
// indexes of patterns the model no longer declares. Indexes are created on expressions of the stored
// JSON, so the database answers a pattern without reading the whole type (ADR 0052).
func (s *Store) EnsureIndexes(ctx context.Context, model *contentschema.Model) error {
	want := map[string]string{}
	types := make([]string, 0, len(model.Collections))
	for name := range model.Collections {
		types = append(types, name)
	}
	slices.Sort(types)
	for _, typ := range types {
		if !nameOK.MatchString(typ) {
			return fmt.Errorf("type name %q cannot have an index", typ)
		}
		coll := model.Collections[typ]
		for _, p := range coll.AccessPatterns {
			name := indexPrefix + typ + "_" + p.Name
			cols := []string{"type"}
			for _, f := range p.Equal {
				if !nameOK.MatchString(f) {
					return fmt.Errorf("field name %q cannot have an index", f)
				}
				cols = append(cols, "json_extract(data, '$."+f+"')")
			}
			if p.Sort != "" && p.Sort != "id" {
				if !nameOK.MatchString(p.Sort) {
					return fmt.Errorf("field name %q cannot have an index", p.Sort)
				}
				cols = append(cols, "json_extract(data, '$."+p.Sort+"')")
			}
			cols = append(cols, "id")
			want[name] = fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON records (%s)", name, strings.Join(cols, ", "))
		}
	}
	stale, err := s.ownIndexes(ctx)
	if err != nil {
		return err
	}
	for _, name := range stale {
		if _, ok := want[name]; !ok {
			if _, err := s.db.ExecContext(ctx, "DROP INDEX IF EXISTS "+name); err != nil {
				return fmt.Errorf("drop index %s: %w", name, err)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if _, err := s.db.ExecContext(ctx, want[name]); err != nil {
			return fmt.Errorf("create index %s: %w", name, err)
		}
	}
	return nil
}

// ownIndexes lists the pattern indexes in the database.
func (s *Store) ownIndexes(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE ?`, indexPrefix+"%")
	if err != nil {
		return nil, fmt.Errorf("list indexes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan index: %w", err)
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// scanRecords reads the rows of a records query into records of one type.
func scanRecords(rows *sql.Rows, typ string) ([]content.Record, error) {
	defer func() { _ = rows.Close() }()
	var out []content.Record
	for rows.Next() {
		var id, data, owner string
		var published int
		var live, firstPub, lastPub, deleted, translations, liveTr, updated, updatedBy, review, schedule sql.NullString
		if err := rows.Scan(&id, &published, &data, &owner, &live, &firstPub, &lastPub, &deleted, &translations, &liveTr, &updated, &updatedBy, &review, &schedule); err != nil {
			return nil, fmt.Errorf("scan record: %w", err)
		}
		rec, err := decode(id, typ, published, data, owner, live, firstPub, lastPub, deleted, translations, liveTr)
		if err != nil {
			return nil, err
		}
		rec.UpdatedAt, rec.UpdatedBy = parseNullTime(updated), updatedBy.String
		if rec.Review, err = parseReview(review); err != nil {
			return nil, err
		}
		if rec.Schedule, err = parseScheduleJSON(schedule); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	return out, nil
}
