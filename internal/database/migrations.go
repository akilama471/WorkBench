package database

import (
	"database/sql"
	"fmt"
)

type Migration struct {
	Version     int
	Description string
	Up          func(tx *sql.Tx) error
}

func (d *Database) runMigrations() error {
	_, err := d.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		return fmt.Errorf("failed to create schema_version table: %w", err)
	}

	migrations := getMigrations()

	for _, m := range migrations {
		applied, err := d.isMigrationApplied(m.Version)
		if err != nil {
			return fmt.Errorf("failed to check migration %d: %w", m.Version, err)
		}

		if applied {
			continue
		}

		tx, err := d.db.Begin()
		if err != nil {
			return fmt.Errorf("failed to begin transaction for migration %d: %w", m.Version, err)
		}

		if err := m.Up(tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d (%s) failed: %w", m.Version, m.Description, err)
		}

		_, err = tx.Exec(`INSERT INTO schema_version (version) VALUES (?)`, m.Version)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to record migration %d: %w", m.Version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration %d: %w", m.Version, err)
		}
	}

	return nil
}

func (d *Database) isMigrationApplied(version int) (bool, error) {
	var count int
	err := d.db.QueryRow(`SELECT COUNT(*) FROM schema_version WHERE version = ?`, version).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func getMigrations() []Migration {
	return []Migration{
		{
			Version:     1,
			Description: "create settings table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS settings (
						key TEXT PRIMARY KEY,
						value TEXT NOT NULL,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
					)
				`)
				return err
			},
		},
		{
			Version:     2,
			Description: "create installed_packages table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS installed_packages (
						id TEXT NOT NULL,
						name TEXT NOT NULL,
						version TEXT NOT NULL,
						platform TEXT NOT NULL,
						architecture TEXT NOT NULL,
						type TEXT NOT NULL,
						install_path TEXT NOT NULL,
						installed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						PRIMARY KEY (id, version, platform, architecture)
					)
				`)
				return err
			},
		},
		{
			Version:     3,
			Description: "create projects table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS projects (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						name TEXT NOT NULL,
						path TEXT NOT NULL UNIQUE,
						type TEXT NOT NULL,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
					)
				`)
				return err
			},
		},
		{
			Version:     4,
			Description: "create active_runtime table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS active_runtimes (
						runtime_id TEXT PRIMARY KEY,
						version TEXT NOT NULL,
						activated_at DATETIME DEFAULT CURRENT_TIMESTAMP
					)
				`)
				return err
			},
		},
		{
			Version:     5,
			Description: "create service_ports table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS service_ports (
						service_id TEXT NOT NULL,
						port_name TEXT NOT NULL,
						port INTEGER NOT NULL,
						PRIMARY KEY (service_id, port_name)
					)
				`)
				return err
			},
		},
		{
			Version:     6,
			Description: "create sites table",
			Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(`
					CREATE TABLE IF NOT EXISTS sites (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						name TEXT NOT NULL,
						domain TEXT NOT NULL UNIQUE,
						document_root TEXT NOT NULL,
						project_id INTEGER,
						web_server TEXT NOT NULL DEFAULT 'apache',
						php_version TEXT,
						ssl_enabled INTEGER NOT NULL DEFAULT 0,
						aliases TEXT,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP
					)
				`)
				return err
			},
		},
		{
			Version:     7,
			Description: "add extra_directives and project_id index to sites",
			Up: func(tx *sql.Tx) error {
				cols, err := tableColumns(tx, "sites")
				if err != nil {
					return err
				}
				if !cols["extra_directives"] {
					if _, err := tx.Exec(`ALTER TABLE sites ADD COLUMN extra_directives TEXT`); err != nil {
						return err
					}
				}
				if !cols["updated_at"] {
					if _, err := tx.Exec(`ALTER TABLE sites ADD COLUMN updated_at DATETIME`); err != nil {
						return err
					}
				}
				_, err = tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_sites_project ON sites(project_id) WHERE project_id IS NOT NULL AND project_id > 0`)
				return err
			},
		},
	}
}

func tableColumns(tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}
