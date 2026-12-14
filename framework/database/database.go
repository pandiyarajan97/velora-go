package database

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrRecordNotFound is returned when FirstOrFail / FindOrFail finds no record.
var ErrRecordNotFound = errors.New("database: record not found")

// Row represents a database record as a column map.
type Row map[string]any

// TableData holds table schema metadata, auto-increment counter, and rows.
type TableData struct {
	Name       string            `json:"name"`
	Columns    map[string]string `json:"columns"`
	AutoInc    int64             `json:"auto_inc"`
	Rows       []Row             `json:"rows"`
}

// StoreState is the persisted snapshot of all tables.
type StoreState struct {
	Tables map[string]*TableData `json:"tables"`
}

// DatabaseManager manages tables, queries, transactions, and persistence.
type DatabaseManager struct {
	mu       sync.RWMutex
	filePath string
	state    *StoreState
}

// NewManager creates a DatabaseManager (:memory: or JSON file-backed).
func NewManager(filePath string) (*DatabaseManager, error) {
	dm := &DatabaseManager{
		filePath: filePath,
		state:    &StoreState{Tables: map[string]*TableData{}},
	}
	if filePath != "" && filePath != ":memory:" {
		if err := dm.load(); err != nil {
			return nil, err
		}
	}
	return dm, nil
}

func (dm *DatabaseManager) load() error {
	data, err := os.ReadFile(dm.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	return json.Unmarshal(data, dm.state)
}

func (dm *DatabaseManager) persistLocked() error {
	if dm.filePath == "" || dm.filePath == ":memory:" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dm.filePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(dm.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(dm.filePath, data, 0o644)
}

func cloneRow(r Row) Row {
	if r == nil {
		return nil
	}
	out := make(Row, len(r))
	for k, v := range r {
		out[k] = v
	}
	return out
}

// Transaction executes fn with snapshot rollback if fn returns an error.
func (dm *DatabaseManager) Transaction(fn func(*DatabaseManager) error) error {
	dm.mu.RLock()
	snapBytes, err := json.Marshal(dm.state)
	dm.mu.RUnlock()
	if err != nil {
		return err
	}

	if err := fn(dm); err != nil {
		var restored StoreState
		if uErr := json.Unmarshal(snapBytes, &restored); uErr == nil {
			dm.mu.Lock()
			dm.state = &restored
			_ = dm.persistLocked()
			dm.mu.Unlock()
		}
		return err
	}
	return nil
}

// Table begins a fluent QueryBuilder on the given table name.
func (dm *DatabaseManager) Table(name string) *QueryBuilder {
	return &QueryBuilder{dm: dm, table: name}
}

// Schema returns a SchemaBuilder bound to this DatabaseManager.
func (dm *DatabaseManager) Schema() *SchemaBuilder {
	return &SchemaBuilder{dm: dm}
}

// Blueprint defines DDL columns for Schema.Create.
type Blueprint struct {
	Columns map[string]string
}

func (b *Blueprint) ID()                        { b.Columns["id"] = "integer primary key autoincrement" }
func (b *Blueprint) String(name string)         { b.Columns[name] = "text" }
func (b *Blueprint) Text(name string)           { b.Columns[name] = "text" }
func (b *Blueprint) Integer(name string)        { b.Columns[name] = "integer" }
func (b *Blueprint) Boolean(name string)        { b.Columns[name] = "boolean" }
func (b *Blueprint) ForeignID(name string)      { b.Columns[name] = "integer" }
func (b *Blueprint) JSON(name string)           { b.Columns[name] = "json" }
func (b *Blueprint) Timestamps()                { b.Columns["created_at"] = "timestamp"; b.Columns["updated_at"] = "timestamp" }
func (b *Blueprint) SoftDeletes()               { b.Columns["deleted_at"] = "timestamp" }
func (b *Blueprint) Timestamp(name string)      { b.Columns[name] = "timestamp" }

// SchemaBuilder handles table creation and dropping.
type SchemaBuilder struct {
	dm *DatabaseManager
}

// Create creates a table if it does not already exist.
func (s *SchemaBuilder) Create(table string, define func(*Blueprint)) error {
	bp := &Blueprint{Columns: map[string]string{}}
	define(bp)
	s.dm.mu.Lock()
	defer s.dm.mu.Unlock()
	if _, exists := s.dm.state.Tables[table]; exists {
		return nil
	}
	s.dm.state.Tables[table] = &TableData{
		Name:    table,
		Columns: bp.Columns,
		Rows:    []Row{},
	}
	return s.dm.persistLocked()
}

// HasTable reports whether a table exists.
func (s *SchemaBuilder) HasTable(table string) bool {
	s.dm.mu.RLock()
	defer s.dm.mu.RUnlock()
	_, ok := s.dm.state.Tables[table]
	return ok
}

// DropIfExists removes a table if it exists.
func (s *SchemaBuilder) DropIfExists(table string) error {
	s.dm.mu.Lock()
	defer s.dm.mu.Unlock()
	delete(s.dm.state.Tables, table)
	return s.dm.persistLocked()
}

type condition struct {
	col string
	op  string
	val any
	or  bool
}

type orderClause struct {
	col  string
	desc bool
}

// PaginatedResult holds paginated records and pagination metadata.
type PaginatedResult struct {
	Data        []Row `json:"data"`
	Total       int   `json:"total"`
	PerPage     int   `json:"per_page"`
	CurrentPage int   `json:"current_page"`
	LastPage    int   `json:"last_page"`
}

// QueryBuilder builds fluent, parameterized queries over a table.
type QueryBuilder struct {
	dm       *DatabaseManager
	table    string
	wheres   []condition
	orders   []orderClause
	limitVal int
	offset   int
}

// Where adds an AND equality or comparison condition (Where(col, val) or Where(col, op, val)).
func (q *QueryBuilder) Where(col string, args ...any) *QueryBuilder {
	op, val := "=", any(nil)
	if len(args) == 1 {
		val = args[0]
	} else if len(args) >= 2 {
		op = fmt.Sprint(args[0])
		val = args[1]
	}
	q.wheres = append(q.wheres, condition{col: col, op: op, val: val})
	return q
}

// OrWhere adds an OR condition.
func (q *QueryBuilder) OrWhere(col string, args ...any) *QueryBuilder {
	op, val := "=", any(nil)
	if len(args) == 1 {
		val = args[0]
	} else if len(args) >= 2 {
		op = fmt.Sprint(args[0])
		val = args[1]
	}
	q.wheres = append(q.wheres, condition{col: col, op: op, val: val, or: true})
	return q
}

// WhereNull filters rows where column is nil.
func (q *QueryBuilder) WhereNull(col string) *QueryBuilder {
	q.wheres = append(q.wheres, condition{col: col, op: "IS NULL"})
	return q
}

// WhereNotNull filters rows where column is non-nil.
func (q *QueryBuilder) WhereNotNull(col string) *QueryBuilder {
	q.wheres = append(q.wheres, condition{col: col, op: "IS NOT NULL"})
	return q
}

// WhereIn filters rows where column matches any value in values.
func (q *QueryBuilder) WhereIn(col string, values []any) *QueryBuilder {
	q.wheres = append(q.wheres, condition{col: col, op: "IN", val: values})
	return q
}

// OrderBy adds a sort order.
func (q *QueryBuilder) OrderBy(col string, dir ...string) *QueryBuilder {
	desc := len(dir) > 0 && strings.EqualFold(dir[0], "desc")
	q.orders = append(q.orders, orderClause{col: col, desc: desc})
	return q
}

// Latest orders descending by the specified column (default "created_at").
func (q *QueryBuilder) Latest(col ...string) *QueryBuilder {
	c := "created_at"
	if len(col) > 0 && col[0] != "" {
		c = col[0]
	}
	return q.OrderBy(c, "desc")
}

// Limit caps the number of returned rows.
func (q *QueryBuilder) Limit(n int) *QueryBuilder {
	q.limitVal = n
	return q
}

// Offset skips n rows.
func (q *QueryBuilder) Offset(n int) *QueryBuilder {
	q.offset = n
	return q
}

func (q *QueryBuilder) matches(row Row) bool {
	if len(q.wheres) == 0 {
		return true
	}
	result := evalCondition(row, q.wheres[0])
	for _, cond := range q.wheres[1:] {
		curr := evalCondition(row, cond)
		if cond.or {
			result = result || curr
		} else {
			result = result && curr
		}
	}
	return result
}

func evalCondition(row Row, c condition) bool {
	rv, exists := row[c.col]
	switch strings.ToUpper(c.op) {
	case "IS NULL":
		return !exists || rv == nil
	case "IS NOT NULL":
		return exists && rv != nil
	case "IN":
		vals, _ := c.val.([]any)
		for _, item := range vals {
			if valuesEqual(rv, item) {
				return true
			}
		}
		return false
	case "=", "==":
		return valuesEqual(rv, c.val)
	case "!=", "<>":
		return !valuesEqual(rv, c.val)
	case ">", ">=", "<", "<=":
		cmp := compareValues(rv, c.val)
		switch c.op {
		case ">":
			return cmp > 0
		case ">=":
			return cmp >= 0
		case "<":
			return cmp < 0
		case "<=":
			return cmp <= 0
		}
	}
	return false
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if fa, okA := toFloat64(a); okA {
		if fb, okB := toFloat64(b); okB {
			return fa == fb
		}
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func compareValues(a, b any) int {
	if fa, okA := toFloat64(a); okA {
		if fb, okB := toFloat64(b); okB {
			if fa < fb {
				return -1
			}
			if fa > fb {
				return 1
			}
			return 0
		}
	}
	sa, sb := fmt.Sprint(a), fmt.Sprint(b)
	return strings.Compare(sa, sb)
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	default:
		return 0, false
	}
}

// ToInt64 converts numeric JSON/int values to int64.
func ToInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	default:
		return 0
	}
}

// Get returns all matching rows.
func (q *QueryBuilder) Get() ([]Row, error) {
	q.dm.mu.RLock()
	tbl, exists := q.dm.state.Tables[q.table]
	if !exists {
		q.dm.mu.RUnlock()
		return nil, fmt.Errorf("database: table %q does not exist", q.table)
	}
	var out []Row
	for _, r := range tbl.Rows {
		if q.matches(r) {
			out = append(out, cloneRow(r))
		}
	}
	q.dm.mu.RUnlock()

	if len(q.orders) > 0 {
		sort.SliceStable(out, func(i, j int) bool {
			for _, o := range q.orders {
				cmp := compareValues(out[i][o.col], out[j][o.col])
				if cmp == 0 {
					continue
				}
				if o.desc {
					return cmp > 0
				}
				return cmp < 0
			}
			return false
		})
	}
	if q.offset > 0 {
		if q.offset >= len(out) {
			return []Row{}, nil
		}
		out = out[q.offset:]
	}
	if q.limitVal > 0 && q.limitVal < len(out) {
		out = out[:q.limitVal]
	}
	return out, nil
}

// First returns the first matching row or nil.
func (q *QueryBuilder) First() (Row, error) {
	rows, err := q.Limit(1).Get()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// FirstOrFail returns the first matching row or ErrRecordNotFound.
func (q *QueryBuilder) FirstOrFail() (Row, error) {
	row, err := q.First()
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrRecordNotFound
	}
	return row, nil
}

// Find finds a record by id.
func (q *QueryBuilder) Find(id any) (Row, error) {
	return q.Where("id", id).First()
}

// Count returns the count of matching rows.
func (q *QueryBuilder) Count() (int, error) {
	rows, err := q.Get()
	if err != nil {
		return 0, err
	}
	return len(rows), nil
}

// Paginate returns paginated records and metadata.
func (q *QueryBuilder) Paginate(perPage, page int) (*PaginatedResult, error) {
	if perPage <= 0 {
		perPage = 15
	}
	if page <= 0 {
		page = 1
	}
	all, err := q.Get()
	if err != nil {
		return nil, err
	}
	total := len(all)
	lastPage := (total + perPage - 1) / perPage
	if lastPage == 0 {
		lastPage = 1
	}
	start := (page - 1) * perPage
	if start >= total {
		return &PaginatedResult{Data: []Row{}, Total: total, PerPage: perPage, CurrentPage: page, LastPage: lastPage}, nil
	}
	end := start + perPage
	if end > total {
		end = total
	}
	return &PaginatedResult{
		Data:        all[start:end],
		Total:       total,
		PerPage:     perPage,
		CurrentPage: page,
		LastPage:    lastPage,
	}, nil
}

// Insert inserts a new row, assigning auto-increment id if not supplied.
func (q *QueryBuilder) Insert(data Row) (Row, error) {
	q.dm.mu.Lock()
	defer q.dm.mu.Unlock()
	tbl, exists := q.dm.state.Tables[q.table]
	if !exists {
		return nil, fmt.Errorf("database: table %q does not exist", q.table)
	}
	row := cloneRow(data)
	if _, hasID := row["id"]; !hasID {
		tbl.AutoInc++
		row["id"] = tbl.AutoInc
	} else if idVal := ToInt64(row["id"]); idVal > tbl.AutoInc {
		tbl.AutoInc = idVal
	}
	tbl.Rows = append(tbl.Rows, row)
	if err := q.dm.persistLocked(); err != nil {
		return nil, err
	}
	return cloneRow(row), nil
}

// Update modifies all matching rows and returns the count updated.
func (q *QueryBuilder) Update(updates Row) (int, error) {
	q.dm.mu.Lock()
	defer q.dm.mu.Unlock()
	tbl, exists := q.dm.state.Tables[q.table]
	if !exists {
		return 0, fmt.Errorf("database: table %q does not exist", q.table)
	}
	count := 0
	for _, r := range tbl.Rows {
		if q.matches(r) {
			for k, v := range updates {
				r[k] = v
			}
			count++
		}
	}
	if err := q.dm.persistLocked(); err != nil {
		return 0, err
	}
	return count, nil
}

// Delete removes matching rows permanently and returns the deleted count.
func (q *QueryBuilder) Delete() (int, error) {
	q.dm.mu.Lock()
	defer q.dm.mu.Unlock()
	tbl, exists := q.dm.state.Tables[q.table]
	if !exists {
		return 0, fmt.Errorf("database: table %q does not exist", q.table)
	}
	kept := make([]Row, 0, len(tbl.Rows))
	deleted := 0
	for _, r := range tbl.Rows {
		if q.matches(r) {
			deleted++
		} else {
			kept = append(kept, r)
		}
	}
	tbl.Rows = kept
	if err := q.dm.persistLocked(); err != nil {
		return 0, err
	}
	return deleted, nil
}

// Migration defines a versioned schema change.
type Migration struct {
	Name string
	Up   func(*SchemaBuilder) error
	Down func(*SchemaBuilder) error
}

// Migrator tracks and executes schema migrations in batches.
type Migrator struct {
	dm         *DatabaseManager
	migrations []Migration
}

// NewMigrator constructs a Migrator for a DatabaseManager.
func NewMigrator(dm *DatabaseManager, migrations []Migration) *Migrator {
	return &Migrator{dm: dm, migrations: migrations}
}

func (m *Migrator) ensureMigrationsTable() error {
	return m.dm.Schema().Create("migrations", func(t *Blueprint) {
		t.ID()
		t.String("migration")
		t.Integer("batch")
		t.Timestamp("created_at")
	})
}

// Run applies all pending migrations and returns the executed migration names.
func (m *Migrator) Run() ([]string, error) {
	if err := m.ensureMigrationsTable(); err != nil {
		return nil, err
	}
	rows, err := m.dm.Table("migrations").Get()
	if err != nil {
		return nil, err
	}
	applied := map[string]bool{}
	maxBatch := int64(0)
	for _, r := range rows {
		applied[fmt.Sprint(r["migration"])] = true
		if b := ToInt64(r["batch"]); b > maxBatch {
			maxBatch = b
		}
	}
	nextBatch := maxBatch + 1
	var ran []string
	schema := m.dm.Schema()
	for _, mig := range m.migrations {
		if applied[mig.Name] {
			continue
		}
		if err := mig.Up(schema); err != nil {
			return ran, err
		}
		if _, err := m.dm.Table("migrations").Insert(Row{
			"migration":  mig.Name,
			"batch":      nextBatch,
			"created_at": time.Now().UTC().Format(time.RFC3339),
		}); err != nil {
			return ran, err
		}
		ran = append(ran, mig.Name)
	}
	return ran, nil
}

// Rollback reverts the last migration batch.
func (m *Migrator) Rollback() ([]string, error) {
	if err := m.ensureMigrationsTable(); err != nil {
		return nil, err
	}
	rows, err := m.dm.Table("migrations").Get()
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	maxBatch := int64(0)
	for _, r := range rows {
		if b := ToInt64(r["batch"]); b > maxBatch {
			maxBatch = b
		}
	}
	byName := map[string]Migration{}
	for _, mig := range m.migrations {
		byName[mig.Name] = mig
	}
	var rolled []string
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		if ToInt64(r["batch"]) != maxBatch {
			continue
		}
		name := fmt.Sprint(r["migration"])
		if mig, ok := byName[name]; ok && mig.Down != nil {
			if err := mig.Down(m.dm.Schema()); err != nil {
				return rolled, err
			}
		}
		_, _ = m.dm.Table("migrations").Where("migration", name).Delete()
		rolled = append(rolled, name)
	}
	return rolled, nil
}

// Refresh rolls back all migrations and re-runs them.
func (m *Migrator) Refresh() ([]string, error) {
	for {
		rolled, err := m.Rollback()
		if err != nil {
			return nil, err
		}
		if len(rolled) == 0 {
			break
		}
	}
	return m.Run()
}

// ModelObserver hooks into model lifecycle events.
type ModelObserver struct {
	Creating func(Row)
	Created  func(Row)
	Updating func(Row)
	Updated  func(Row)
	Deleting func(Row)
	Deleted  func(Row)
}

// ModelConfig configures an Eloquent-style table repository.
type ModelConfig struct {
	Table       string
	Fillable    []string
	Hidden      []string
	Timestamps  bool
	SoftDeletes bool
	Observers   []ModelObserver
}

// Model provides an Eloquent-inspired Active Record repository API.
type Model struct {
	dm  *DatabaseManager
	cfg ModelConfig
}

// NewModel creates a Model repository bound to a DatabaseManager.
func NewModel(dm *DatabaseManager, cfg ModelConfig) *Model {
	return &Model{dm: dm, cfg: cfg}
}

// Query returns a QueryBuilder automatically excluding soft-deleted rows.
func (m *Model) Query() *QueryBuilder {
	qb := m.dm.Table(m.cfg.Table)
	if m.cfg.SoftDeletes {
		qb.WhereNull("deleted_at")
	}
	return qb
}

// WithTrashed returns a QueryBuilder including soft-deleted rows.
func (m *Model) WithTrashed() *QueryBuilder {
	return m.dm.Table(m.cfg.Table)
}

// Create inserts a fillable record with timestamps and lifecycle observers.
func (m *Model) Create(input Row) (Row, error) {
	data := m.filterFillable(input)
	now := time.Now().UTC().Format(time.RFC3339)
	if m.cfg.Timestamps {
		if _, ok := data["created_at"]; !ok {
			data["created_at"] = now
		}
		if _, ok := data["updated_at"]; !ok {
			data["updated_at"] = now
		}
	}
	for _, obs := range m.cfg.Observers {
		if obs.Creating != nil {
			obs.Creating(data)
		}
	}
	created, err := m.dm.Table(m.cfg.Table).Insert(data)
	if err != nil {
		return nil, err
	}
	for _, obs := range m.cfg.Observers {
		if obs.Created != nil {
			obs.Created(created)
		}
	}
	return created, nil
}

// UpdateByID updates a record by ID.
func (m *Model) UpdateByID(id any, input Row) (Row, error) {
	data := m.filterFillable(input)
	if m.cfg.Timestamps {
		data["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	}
	for _, obs := range m.cfg.Observers {
		if obs.Updating != nil {
			obs.Updating(data)
		}
	}
	if _, err := m.Query().Where("id", id).Update(data); err != nil {
		return nil, err
	}
	updated, err := m.FindOrFail(id)
	if err != nil {
		return nil, err
	}
	for _, obs := range m.cfg.Observers {
		if obs.Updated != nil {
			obs.Updated(updated)
		}
	}
	return updated, nil
}

// Find finds a record by ID (excluding soft-deleted rows).
func (m *Model) Find(id any) (Row, error) {
	return m.Query().Where("id", id).First()
}

// FindOrFail finds a record by ID or returns ErrRecordNotFound.
func (m *Model) FindOrFail(id any) (Row, error) {
	return m.Query().Where("id", id).FirstOrFail()
}

// Delete soft-deletes (if enabled) or permanently deletes a record by ID.
func (m *Model) Delete(id any) error {
	row, err := m.FindOrFail(id)
	if err != nil {
		return err
	}
	for _, obs := range m.cfg.Observers {
		if obs.Deleting != nil {
			obs.Deleting(row)
		}
	}
	if m.cfg.SoftDeletes {
		_, err = m.dm.Table(m.cfg.Table).Where("id", id).Update(Row{
			"deleted_at": time.Now().UTC().Format(time.RFC3339),
		})
	} else {
		_, err = m.dm.Table(m.cfg.Table).Where("id", id).Delete()
	}
	if err != nil {
		return err
	}
	for _, obs := range m.cfg.Observers {
		if obs.Deleted != nil {
			obs.Deleted(row)
		}
	}
	return nil
}

// Restore restores a soft-deleted record by ID.
func (m *Model) Restore(id any) error {
	if !m.cfg.SoftDeletes {
		return nil
	}
	_, err := m.dm.Table(m.cfg.Table).Where("id", id).Update(Row{"deleted_at": nil})
	return err
}

// Sanitize strips hidden fields (such as password) before serialization.
func (m *Model) Sanitize(row Row) Row {
	if row == nil {
		return nil
	}
	out := cloneRow(row)
	for _, h := range m.cfg.Hidden {
		delete(out, h)
	}
	return out
}

func (m *Model) filterFillable(input Row) Row {
	if len(m.cfg.Fillable) == 0 {
		return cloneRow(input)
	}
	allowed := map[string]bool{}
	for _, f := range m.cfg.Fillable {
		allowed[f] = true
	}
	out := Row{}
	for k, v := range input {
		if allowed[k] {
			out[k] = v
		}
	}
	return out
}
