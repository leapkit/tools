package tests

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestDBToolEndToEnd(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	env := map[string]string{"DATABASE_URL": dbPath}

	result := runTool(t, dbBinary, dir, env, "create")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "Database created successfully")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected database file to exist: %v", err)
	}

	result = runTool(t, dbBinary, dir, env, "generate_migration", "create_posts")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "Migration file `create_posts` generated")

	generated, err := filepath.Glob(filepath.Join(dir, "internal", "system", "migrations", "*_create_posts.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 1 {
		t.Fatalf("expected one generated migration, got %v", generated)
	}
	content, err := os.ReadFile(generated[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "create_posts") {
		t.Fatalf("expected generated migration to mention its name, got %q", content)
	}

	migrationsDir := filepath.Join(dir, "internal", "system", "migrations")
	if err := os.WriteFile(filepath.Join(migrationsDir, "19990101000000_create_users.sql"), []byte("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL);"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generated[0], []byte("CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT NOT NULL);"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(migrationsDir, "29990101000000_seed_users.sql"), []byte("INSERT INTO users (name) VALUES ('alice');"), 0o644); err != nil {
		t.Fatal(err)
	}

	result = runTool(t, dbBinary, dir, env, "migrate")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "Migrations ran successfully")

	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM users WHERE name = ?", "alice"); got != 1 {
		t.Fatalf("expected seeded user, got %d rows", got)
	}
	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", "posts"); got != 1 {
		t.Fatalf("expected posts table to exist, got %d", got)
	}
	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM schema_migrations"); got != 3 {
		t.Fatalf("expected 3 recorded migrations, got %d", got)
	}

	// Running migrations again must not re-apply them.
	result = runTool(t, dbBinary, dir, env, "migrate")
	requireExit(t, result, 0)
	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM schema_migrations"); got != 3 {
		t.Fatalf("expected migrations to remain recorded once, got %d", got)
	}

	sqliteExec(t, dbPath, "INSERT INTO users (name) VALUES ('bob')")

	// Reset must recreate the database and re-run all migrations from scratch.
	result = runTool(t, dbBinary, dir, env, "reset")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "Database reset successfully")
	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM users WHERE name = 'bob'"); got != 0 {
		t.Fatalf("expected reset to remove existing rows, got %d", got)
	}
	if got := sqliteQueryInt(t, dbPath, "SELECT COUNT(*) FROM users WHERE name = 'alice'"); got != 1 {
		t.Fatalf("expected seeded migration to rerun after reset, got %d rows", got)
	}

	result = runTool(t, dbBinary, dir, env, "drop")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "Database dropped successfully")
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("expected database file to be removed, stat error: %v", err)
	}
}

func TestDBToolGenerateMigrationWithCustomFolder(t *testing.T) {
	dir := t.TempDir()

	result := runTool(t, dbBinary, dir, nil,
		"generate_migration", "add_roles", "--migration.folder=custom/migrations",
	)
	requireExit(t, result, 0)

	matches, err := filepath.Glob(filepath.Join(dir, "custom", "migrations", "*_add_roles.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one migration in custom folder, got %v", matches)
	}
}

func TestDBToolFailsOnBrokenMigration(t *testing.T) {
	dir := t.TempDir()
	migrationsDir := filepath.Join(dir, "internal", "system", "migrations")
	if err := os.MkdirAll(migrationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(migrationsDir, "20240101000000_broken.sql"), []byte("NOT VALID SQL"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := runTool(t, dbBinary, dir, map[string]string{
		"DATABASE_URL": filepath.Join(dir, "app.db"),
	}, "migrate")
	requireExit(t, result, 1)
	requireContains(t, result.combined(), "Operation failed")
	requireContains(t, result.combined(), "error running migration")
}

func openSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func sqliteQueryInt(t *testing.T, path, query string, args ...any) int {
	t.Helper()

	var value int
	if err := openSQLite(t, path).QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}

	return value
}

func sqliteExec(t *testing.T, path, query string, args ...any) {
	t.Helper()

	if _, err := openSQLite(t, path).Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func requireExit(t *testing.T, result commandResult, want int) {
	t.Helper()

	if result.exitCode != want {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.exitCode, want, result.stdout, result.stderr)
	}
}

func requireContains(t *testing.T, got, want string) {
	t.Helper()

	if !strings.Contains(got, want) {
		t.Fatalf("expected output to contain %q, got:\n%s", want, got)
	}
}
