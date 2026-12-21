package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const tableName = "schema_migrations"

type Migration struct {
	Version int64
	Name    string
	SQL     string
}

type Runner struct {
	migrations []Migration
}

func NewRunner(migrations ...Migration) (Runner, error) {
	ordered := append([]Migration(nil), migrations...)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].Version < ordered[j].Version
	})

	for i, migration := range ordered {
		if migration.Version <= 0 {
			return Runner{}, fmt.Errorf("migration version must be positive: %d", migration.Version)
		}
		if strings.TrimSpace(migration.Name) == "" {
			return Runner{}, fmt.Errorf("migration %d has empty name", migration.Version)
		}
		if strings.TrimSpace(migration.SQL) == "" {
			return Runner{}, fmt.Errorf("migration %d has empty SQL", migration.Version)
		}
		if i > 0 && ordered[i-1].Version == migration.Version {
			return Runner{}, fmt.Errorf("duplicate migration version: %d", migration.Version)
		}
	}

	return Runner{migrations: ordered}, nil
}

func LoadDir(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migration directory: %w", err)
	}

	migrations := make([]Migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		version, name, ok := parseFilename(entry.Name())
		if !ok {
			return nil, fmt.Errorf("migration filename must be <version>_<name>.sql: %s", entry.Name())
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		migrations = append(migrations, Migration{Version: version, Name: name, SQL: string(content)})
	}

	runner, err := NewRunner(migrations...)
	if err != nil {
		return nil, err
	}
	return runner.migrations, nil
}

func (r Runner) Apply(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
	); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}

	for _, migration := range r.migrations {
		if err := applyOne(ctx, db, migration); err != nil {
			return err
		}
	}
	return nil
}

func applyOne(ctx context.Context, db *sql.DB, migration Migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %d: %w", migration.Version, err)
	}
	rollback := true
	defer func() {
		if rollback {
			_ = tx.Rollback()
		}
	}()

	var applied bool
	err = tx.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)",
		migration.Version,
	).Scan(&applied)
	if err != nil {
		return fmt.Errorf("check migration %d: %w", migration.Version, err)
	}
	if applied {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit skipped migration %d: %w", migration.Version, err)
		}
		rollback = false
		return nil
	}

	if _, err := tx.ExecContext(ctx, migration.SQL); err != nil {
		return fmt.Errorf("apply migration %d (%s): %w", migration.Version, migration.Name, err)
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, name) VALUES ($1, $2)",
		migration.Version, migration.Name,
	); err != nil {
		return fmt.Errorf("record migration %d: %w", migration.Version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %d: %w", migration.Version, err)
	}
	rollback = false
	return nil
}

func parseFilename(filename string) (int64, string, bool) {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	parts := strings.SplitN(base, "_", 2)
	if len(parts) != 2 || parts[1] == "" {
		return 0, "", false
	}
	version, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || version <= 0 {
		return 0, "", false
	}
	return version, parts[1], true
}
