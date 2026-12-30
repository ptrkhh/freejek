// Package storetest runs a throwaway Postgres for tests, set up like a Supabase project, with Freejek's schema.
// Each test gets a database of its own, copied from a template.
package storetest

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5"

	"github.com/ptrkhh/freejek/server/migrations"
	"github.com/ptrkhh/freejek/server/store"
)

// The parts of a Supabase project the schema uses.
const supabase = `
create schema auth;
grant usage on schema auth to anon, authenticated;
create table auth.users (id uuid primary key default gen_random_uuid(), email text, raw_user_meta_data jsonb not null default '{}');
create function auth.uid() returns uuid language sql stable as $$ select nullif(current_setting('request.jwt.claim.sub', true), '')::uuid $$;
create schema storage;
create table storage.buckets (id text primary key, name text not null, public boolean default false, file_size_limit bigint, allowed_mime_types text[]);
create publication supabase_realtime;
`

var (
	base string // the server's URL, without a database
	n    atomic.Int64
)

// Main starts Postgres, runs the tests and stops it. Call it from TestMain: os.Exit(storetest.Main(m)).
func Main(m *testing.M) int {
	dir, err := os.MkdirTemp("", "fj-pg-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "storetest:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	port, err := freePort()
	if err != nil {
		fmt.Fprintln(os.Stderr, "storetest:", err)
		return 1
	}
	// Its own runtime directory and port, so `go test ./...` can run packages side by side.
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().Version(embeddedpostgres.V17).Port(port).
		RuntimePath(filepath.Join(dir, "run")).DataPath(filepath.Join(dir, "data")).Logger(nil))
	if err := pg.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "storetest: starting Postgres:", err)
		return 1
	}
	defer pg.Stop()
	base = fmt.Sprintf("postgres://postgres:postgres@localhost:%d/", port)
	if err := setup(); err != nil {
		fmt.Fprintln(os.Stderr, "storetest:", err)
		return 1
	}
	return m.Run()
}

func setup() error {
	if err := exec("postgres", "create role anon nologin; create role authenticated nologin; create role service_role nologin bypassrls"); err != nil {
		return err
	}
	if err := exec("postgres", "create database fj_template"); err != nil {
		return err
	}
	if err := exec("fj_template", supabase); err != nil {
		return err
	}
	db, err := store.Open(base+"fj_template", "", slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Migrate(migrations.Files)
}

func exec(database, sql string) error {
	c, err := pgx.Connect(context.Background(), base+database)
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	_, err = c.Exec(context.Background(), sql)
	return err
}

// DB returns a new database with the schema and no rows.
func DB(t testing.TB) *store.DB { return DBIn(t, "") }

// DBIn is DB with the app's tables in schema, migrated beside the live site's public one, as on the test site.
func DBIn(t testing.TB, schema string) *store.DB {
	t.Helper()
	db, err := store.Open(URL(t), schema, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Migrate(migrations.Files); err != nil { // public: nothing left to run, this loads the column types
		t.Fatal(err)
	}
	return db
}

// URL is a new database as DB makes them, for a test that connects to it in its own way.
func URL(t testing.TB) string {
	t.Helper()
	name := fmt.Sprintf("t%d", n.Add(1))
	if err := exec("postgres", "create database "+name+" template fj_template"); err != nil {
		t.Fatal(err)
	}
	return base + name
}

func freePort() (uint32, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return uint32(l.Addr().(*net.TCPAddr).Port), nil
}
