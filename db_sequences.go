package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq"
)

// Tables that import JSON with explicit SetID(...) values must have their
// PostgreSQL serial sequences resynced afterward.
var importSequenceTables = []string{
	"tasks",
	"epics",
	"stories",
	"knowledge_nodes",
	"definitions",
	"knowledge_bits",
}

func postgresDBURL() string {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		host := os.Getenv("DB_HOST")
		if host == "" {
			host = "localhost"
		}
		user := os.Getenv("DB_USER")
		if user == "" {
			user = "postgres"
		}
		password := os.Getenv("DB_PASSWORD")
		if password == "" {
			password = "postgres"
		}
		name := os.Getenv("DB_NAME")
		if name == "" {
			name = "dashboard"
		}
		dbURL = fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", user, password, host, name)
	}
	return dbURL
}

func isAllowedSequenceTable(table string) bool {
	for _, allowed := range importSequenceTables {
		if table == allowed {
			return true
		}
	}
	return false
}

func syncPostgresIDSequence(ctx context.Context, db *sql.DB, table string) error {
	if !isAllowedSequenceTable(table) {
		return fmt.Errorf("table %q is not allowed for sequence sync", table)
	}

	// Next auto-generated id should be MAX(id) + 1 (or 1 when the table is empty).
	query := fmt.Sprintf(`
		SELECT setval(
			pg_get_serial_sequence('%[1]s', 'id'),
			COALESCE((SELECT MAX(id) FROM %[1]s), 0) + 1,
			false
		)`, table)

	var nextID int64
	if err := db.QueryRowContext(ctx, query).Scan(&nextID); err != nil {
		return fmt.Errorf("sync sequence for %s: %w", table, err)
	}

	log.Printf("Synced %s id sequence: next id will be %d", table, nextID)
	return nil
}

func syncImportSequences(ctx context.Context, db *sql.DB, tables ...string) error {
	if len(tables) == 0 {
		tables = importSequenceTables
	}

	for _, table := range tables {
		if err := syncPostgresIDSequence(ctx, db, table); err != nil {
			return err
		}
	}
	return nil
}

func syncSequencesCLI(tables ...string) error {
	db, err := sql.Open("postgres", postgresDBURL())
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer db.Close()

	ctx := context.Background()
	if len(tables) == 0 {
		log.Println("Syncing all import table sequences...")
		return syncImportSequences(ctx, db)
	}

	log.Printf("Syncing sequences for: %v", tables)
	return syncImportSequences(ctx, db, tables...)
}

func syncSequenceAfterImport(table string) {
	if err := syncSequencesCLI(table); err != nil {
		log.Printf("Warning: failed to sync %s id sequence: %v", table, err)
	}
}
