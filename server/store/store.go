// Package store is Freejek's database layer over Postgres (Supabase): rows as records, filters with {:name}
// parameters, and serializable transactions that run again when they lose a race.
package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// bg is for migrations, which may take their time; all else goes through soon.
var bg = context.Background()

// limit is how long the app waits for one query, or for a free connection: one the network dropped without a word
// would otherwise hold up whoever uses it for minutes.
// shortcut: a visitor who leaves doesn't stop their query. Pass the request's context through once slow queries matter.
const limit = 15 * time.Second

func soon() (context.Context, context.CancelFunc) { return context.WithTimeout(bg, limit) }

type Params map[string]any

type DB struct {
	pool     *pgxpool.Pool
	tx       pgx.Tx // inside RunInTransaction
	conflict *bool  // a statement in tx lost a race, even if fn swallowed the error
	cols     map[string]map[string]column
	log      *slog.Logger
	schema   string // where the app's tables are: "public", or the test site's own (see forSchema)
}

type column struct {
	typ     string // as information_schema names it: text, integer, boolean, uuid, jsonb, timestamp with time zone
	notNull bool
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Open connects to Postgres, with the app's tables in schema ("" = public); call Migrate before using the records API.
func Open(url, schema string, log *slog.Logger) (*DB, error) {
	schema = cmp.Or(schema, "public")
	if !regexp.MustCompile(`^[a-z_][a-z0-9_]*$`).MatchString(schema) {
		return nil, fmt.Errorf("bad schema name %q", schema)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 8 // shortcut: well under the free plan's pooler limit; raise with the plan
	cfg.ConnConfig.ConnectTimeout = limit
	// Every connection names its schema, the live site's too: the pooler may hand on a session the test site set up.
	cfg.AfterConnect = func(_ context.Context, c *pgx.Conn) error {
		ctx, cancel := soon()
		defer cancel()
		_, err := c.Exec(ctx, "set search_path to "+ident(schema)+", extensions")
		return err
	}
	pool, err := pgxpool.NewWithConfig(bg, cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := soon()
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool, log: log, schema: schema}, nil
}

func (db *DB) Close()               { db.pool.Close() }
func (db *DB) Logger() *slog.Logger { return db.log }

func (db *DB) q() querier {
	if db.tx != nil {
		return db.tx
	}
	return db.pool
}

// Migrate runs the .sql files that haven't run yet, in name order, each in a transaction of its own.
func (db *DB) Migrate(files fs.FS) error {
	s := ident(db.schema)
	// Row security with no policies: Supabase's API roles can neither read nor change it.
	if _, err := db.pool.Exec(bg, `create schema if not exists `+s+`;
		create table if not exists `+s+`.schema_migrations (name text primary key, applied timestamptz not null default now());
		alter table `+s+`.schema_migrations enable row level security`); err != nil {
		return err
	}
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	for _, name := range names {
		err := pgx.BeginFunc(bg, db.pool, func(tx pgx.Tx) error {
			var done bool
			if err := tx.QueryRow(bg, "select exists (select 1 from "+s+".schema_migrations where name = $1)", name).Scan(&done); err != nil || done {
				return err
			}
			body, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(bg, forSchema(string(body), db.schema)); err != nil { // no arguments: the simple protocol, so many statements
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(bg, "insert into "+s+".schema_migrations (name) values ($1)", name)
			return err
		})
		if err != nil {
			return err
		}
	}
	return db.loadColumns()
}

// forSchema points a migration, written for the live site's public schema, at the test site's schema in the same
// database. auth.users is shared: the copy's sign-up trigger gets a name of its own and fires only for accounts made
// on the test site (their sign-up says so), so live sign-ups never wait on the copy, nor land in it. The buckets and
// Realtime's publication are shared as they are. TestSchemaIsolation checks the copy changes nothing of the live site's.
func forSchema(sql, schema string) string {
	if schema == "public" {
		return sql
	}
	return strings.NewReplacer(
		"public.", schema+".",
		"schema public", "schema "+schema,
		"trigger new_user after insert on auth.users for each row",
		"trigger "+schema+"_new_user after insert on auth.users for each row when (new.raw_user_meta_data->>'schema' = '"+schema+"')",
	).Replace(sql)
}

func (db *DB) loadColumns() error {
	rows, err := db.pool.Query(bg, "select table_name, column_name, data_type, is_nullable = 'NO' from information_schema.columns where table_schema = $1", db.schema)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols := map[string]map[string]column{}
	for rows.Next() {
		var table, name string
		var c column
		if err := rows.Scan(&table, &name, &c.typ, &c.notNull); err != nil {
			return err
		}
		if cols[table] == nil {
			cols[table] = map[string]column{}
		}
		cols[table][name] = c
	}
	db.cols = cols
	return rows.Err()
}

// RunInTransaction runs fn in a serializable transaction, and again (up to 10 times) when it lost a race with
// another one, so fn must not act outside the database, and must start with a clean slate: what it left in variables
// outside it is still there the second time. Called inside fn, it joins the transaction running.
func (db *DB) RunInTransaction(fn func(tx *DB) error) error {
	if db.tx != nil {
		return fn(db)
	}
	for try := 1; ; try++ {
		err := db.attempt(fn)
		if !Conflict(err) || try == 10 {
			return err
		}
		time.Sleep(time.Duration(1+rand.IntN(10*try)) * time.Millisecond)
	}
}

func (db *DB) attempt(fn func(tx *DB) error) error {
	ctx, cancel := soon()
	t, err := db.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	cancel() // it only covers the begin: fn's queries have limits of their own
	if err != nil {
		return err
	}
	defer func() { // a no-op after Commit
		ctx, cancel := soon()
		defer cancel()
		_ = t.Rollback(ctx)
	}()
	tx := *db
	tx.tx, tx.conflict = t, new(bool)
	if err = fn(&tx); err == nil {
		ctx, cancel := soon()
		defer cancel()
		err = tx.note(t.Commit(ctx))
	}
	if err != nil && *tx.conflict && !Conflict(err) {
		return conflictError{err} // fn turned a lost race into some other error, or ignored it
	}
	return err
}

type conflictError struct{ error }

func (e conflictError) Unwrap() error { return e.error }

// Conflict reports whether err means a transaction lost a race with another and may simply run again.
func Conflict(err error) bool {
	var c conflictError
	var pg *pgconn.PgError
	return errors.As(err, &c) || errors.As(err, &pg) && (pg.Code == "40001" || pg.Code == "40P01")
}

func (db *DB) note(err error) error {
	if err != nil && db.conflict != nil && Conflict(err) {
		*db.conflict = true
	}
	return err
}

// Exec runs a statement with $1… arguments and says how many rows it touched.
func (db *DB) Exec(query string, args ...any) (int64, error) {
	ctx, cancel := soon()
	defer cancel()
	tag, err := db.q().Exec(ctx, query, args...)
	return tag.RowsAffected(), db.note(err)
}

// QueryRow runs a query with $1… arguments that returns at most one row.
func (db *DB) QueryRow(query string, args ...any) pgx.Row {
	ctx, cancel := soon()
	return row{db.q().QueryRow(ctx, query, args...), db, cancel}
}

type row struct {
	pgx.Row
	db     *DB
	cancel context.CancelFunc
}

func (r row) Scan(dest ...any) error {
	defer r.cancel() // the row is read here
	return r.db.note(r.Row.Scan(dest...))
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// FindRecordById returns sql.ErrNoRows for an id that is not there, or not an id at all.
func (db *DB) FindRecordById(table, id string) (*Record, error) {
	if !uuidRe.MatchString(id) { // checked here: a malformed id would otherwise abort the transaction
		return nil, sql.ErrNoRows
	}
	return db.FindFirstRecordByFilter(table, "id = {:id}", Params{"id": id})
}

func (db *DB) FindFirstRecordByFilter(table, filter string, params ...Params) (*Record, error) {
	rs, err := db.FindRecordsByFilter(table, filter, "", 1, 0, params...)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, sql.ErrNoRows
	}
	return rs[0], nil
}

// FindRecordsByFilter takes an SQL condition with {:name} parameters and a sort such as "-created,name"; a limit
// of 0 means all.
func (db *DB) FindRecordsByFilter(table, filter, sort string, limit, offset int, params ...Params) ([]*Record, error) {
	where, args, err := bind(filter, params)
	if err != nil {
		return nil, err
	}
	q := "select * from " + ident(table) + " where " + where
	if sort != "" {
		order, err := orderBy(sort)
		if err != nil {
			return nil, err
		}
		q += " order by " + order
	}
	if limit > 0 {
		q += " limit " + strconv.Itoa(limit)
	}
	if offset > 0 {
		q += " offset " + strconv.Itoa(offset)
	}
	return db.records(table, q, args...)
}

// Select reads the rows of a query with {:name} parameters into out, a pointer to a slice of structs that name its
// columns as JSON fields: for when whole records would be far more than is needed.
func (db *DB) Select(out any, query string, params Params) error {
	q, args, err := bind(query, []Params{params})
	if err != nil {
		return err
	}
	return db.QueryRow("select coalesce(jsonb_agg(x), '[]') from "+q+" x", args...).Scan(out)
}

func (db *DB) CountRecords(table, filter string, params ...Params) (int, error) {
	where, args, err := bind(filter, params)
	if err != nil {
		return 0, err
	}
	var n int
	err = db.QueryRow("select count(*) from "+ident(table)+" where "+where, args...).Scan(&n)
	return n, err
}

// Save inserts a new record, or writes the fields set since it was read, and then reloads it. Fields that are not
// columns of its table are left out. nil is the column's empty value: ” / 0 / false, or null.
func (db *DB) Save(r *Record) error {
	cols, ok := db.cols[r.table]
	if !ok {
		return fmt.Errorf("store: unknown table %q", r.table)
	}
	var names []string
	var args []any
	for k := range r.dirty {
		if c, ok := cols[k]; ok && k != "id" {
			names = append(names, ident(k))
			args = append(args, toDB(c, r.data[k]))
		}
	}
	var q string
	switch {
	case r.isNew:
		if r.Id != "" {
			names, args = append(names, "id"), append(args, r.Id)
		}
		if len(names) == 0 {
			q = "insert into " + ident(r.table) + " default values returning *"
			break
		}
		marks := make([]string, len(args))
		for i := range marks {
			marks[i] = "$" + strconv.Itoa(i+1)
		}
		q = fmt.Sprintf("insert into %s (%s) values (%s) returning *", ident(r.table), strings.Join(names, ", "), strings.Join(marks, ", "))
	case len(names) == 0:
		return nil
	default:
		sets := make([]string, len(names))
		for i, n := range names {
			sets[i] = n + " = $" + strconv.Itoa(i+1)
		}
		args = append(args, r.Id)
		q = fmt.Sprintf("update %s set %s where id = $%d returning *", ident(r.table), strings.Join(sets, ", "), len(args))
	}
	rs, err := db.records(r.table, q, args...)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return sql.ErrNoRows
	}
	*r = *rs[0]
	return nil
}

func (db *DB) Delete(r *Record) error {
	_, err := db.Exec("delete from "+ident(r.table)+" where id = $1", r.Id)
	return err
}

func (db *DB) records(table, query string, args ...any) ([]*Record, error) {
	ctx, cancel := soon()
	defer cancel()
	rows, err := db.q().Query(ctx, query, args...)
	if err != nil {
		return nil, db.note(err)
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	var out []*Record
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, db.note(err)
		}
		r := &Record{table: table, data: make(map[string]any, len(vals)), dirty: map[string]bool{}}
		for i, v := range vals {
			r.data[fields[i].Name] = fromDB(v)
		}
		r.Id, _ = r.data["id"].(string)
		out = append(out, r)
	}
	return out, db.note(rows.Err())
}

func ident(name string) string { return pgx.Identifier{name}.Sanitize() }

var placeholder = regexp.MustCompile(`\{:(\w+)\}`)

// bind turns {:name} into $1… and the values into arguments: ” becomes null (an empty link or time), so comparing
// a uuid column with it matches nothing instead of failing the statement.
func bind(filter string, params []Params) (string, []any, error) {
	if strings.TrimSpace(filter) == "" {
		return "true", nil, nil
	}
	all := Params{}
	for _, p := range params {
		for k, v := range p {
			all[k] = v
		}
	}
	var args []any
	index := map[string]int{}
	missing := ""
	q := placeholder.ReplaceAllStringFunc(filter, func(m string) string {
		name := m[2 : len(m)-1]
		i, ok := index[name]
		if !ok {
			v, ok := all[name]
			if !ok {
				missing = name
			}
			args = append(args, toParam(v))
			i = len(args)
			index[name] = i
		}
		return "$" + strconv.Itoa(i)
	})
	if missing != "" {
		return "", nil, fmt.Errorf("store: no value for {:%s}", missing)
	}
	return "(" + q + ")", args, nil
}

func toParam(v any) any {
	switch x := v.(type) {
	case DateTime:
		if x.IsZero() {
			return nil
		}
		return x.t
	case string:
		if x == "" {
			return nil
		}
	}
	return v
}

var sortRe = regexp.MustCompile(`^[+-]?[a-z_]+$`)

func orderBy(sort string) (string, error) {
	var parts []string
	for _, f := range strings.Split(sort, ",") {
		f = strings.TrimSpace(f)
		if !sortRe.MatchString(f) {
			return "", fmt.Errorf("store: bad sort %q", sort)
		}
		if name, desc := strings.CutPrefix(f, "-"); desc {
			parts = append(parts, ident(name)+" desc")
		} else {
			parts = append(parts, ident(strings.TrimPrefix(f, "+")))
		}
	}
	return strings.Join(parts, ", "), nil
}

func fromDB(v any) any {
	switch x := v.(type) {
	case [16]byte:
		return fmt.Sprintf("%x-%x-%x-%x-%x", x[0:4], x[4:6], x[6:8], x[8:10], x[10:16])
	case int16:
		return int(x)
	case int32:
		return int(x)
	case int64:
		return int(x)
	case time.Time:
		return DateTime{x}
	}
	return v
}

func toDB(c column, v any) any {
	switch x := v.(type) {
	case nil:
		if c.notNull {
			switch c.typ {
			case "text":
				return ""
			case "integer", "bigint", "smallint":
				return 0
			case "boolean":
				return false
			}
		}
		return nil
	case DateTime:
		if x.IsZero() {
			return nil
		}
		return x.t
	case string:
		if x == "" && c.typ != "text" { // an empty link, time or point
			return nil
		}
	}
	return v
}

// Record is a row: its values by column name, and which of them were set since it was read.
type Record struct {
	Id    string
	table string
	data  map[string]any
	dirty map[string]bool
	isNew bool
}

func NewRecord(table string) *Record {
	return &Record{table: table, data: map[string]any{}, dirty: map[string]bool{}, isNew: true}
}

func (r *Record) IsNew() bool      { return r.isNew }
func (r *Record) Get(k string) any { return r.data[k] }

func (r *Record) Set(k string, v any) {
	if k == "id" {
		r.Id, _ = v.(string)
	}
	r.data[k] = v
	r.dirty[k] = true
}

func (r *Record) Load(m map[string]any) {
	for k, v := range m {
		r.Set(k, v)
	}
}

func (r *Record) GetString(k string) string {
	switch x := r.data[k].(type) {
	case nil:
		return ""
	case string:
		return x
	case DateTime:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func (r *Record) GetInt(k string) int {
	switch x := r.data[k].(type) {
	case int:
		return x
	case int64:
		return int(x)
	case int32:
		return int(x)
	case float64:
		return int(x)
	case bool:
		if x {
			return 1
		}
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func (r *Record) GetFloat(k string) float64 {
	switch x := r.data[k].(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

func (r *Record) GetBool(k string) bool {
	b, _ := r.data[k].(bool)
	return b
}

func (r *Record) GetDateTime(k string) DateTime {
	switch x := r.data[k].(type) {
	case DateTime:
		return x
	case time.Time:
		return DateTime{x}
	case string:
		d, _ := ParseDateTime(x)
		return d
	}
	return DateTime{}
}

func (r *Record) GetGeoPoint(k string) GeoPoint {
	switch x := r.data[k].(type) {
	case GeoPoint:
		return x
	case map[string]any:
		lon, _ := x["lon"].(float64)
		lat, _ := x["lat"].(float64)
		return GeoPoint{Lon: lon, Lat: lat}
	}
	return GeoPoint{}
}

func (r *Record) MarshalJSON() ([]byte, error) { return json.Marshal(r.data) }

// DateTime is a time that is zero when unset (null in the database).
type DateTime struct{ t time.Time }

func NowDateTime() DateTime                     { return DateTime{time.Now().UTC()} }
func (d DateTime) Time() time.Time              { return d.t }
func (d DateTime) IsZero() bool                 { return d.t.IsZero() }
func (d DateTime) Add(x time.Duration) DateTime { return DateTime{d.t.Add(x)} }
func (d DateTime) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.t.UTC())
}

// String is how a time goes into a filter: "2006-01-02 15:04:05.000Z", or "" when unset.
func (d DateTime) String() string {
	if d.IsZero() {
		return ""
	}
	return d.t.UTC().Format("2006-01-02 15:04:05.000Z")
}

func ParseDateTime(s string) (DateTime, error) {
	if s == "" {
		return DateTime{}, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return DateTime{t}, nil
		}
	}
	return DateTime{}, fmt.Errorf("store: not a time: %q", s)
}

// GeoPoint is stored as {"lon": …, "lat": …}.
type GeoPoint struct {
	Lon float64 `json:"lon"`
	Lat float64 `json:"lat"`
}
