package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"sshmonitor/internal/sshcheck"
)

type Store struct {
	db *sql.DB
}

type Workspace struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (s *Store) ListWorkspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title FROM workspaces WHERE owner_user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("query workspaces: %w", err)
	}
	defer rows.Close()
	items := make([]Workspace, 0)
	for rows.Next() {
		var item Workspace
		if err := rows.Scan(&item.ID, &item.Title); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) AddWorkspace(ctx context.Context, userID string, workspace Workspace) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO workspaces (id, title, owner_user_id) VALUES ($1, $2, $3)`, workspace.ID, workspace.Title, userID)
	if err != nil {
		return fmt.Errorf("insert workspace: %w", err)
	}
	return nil
}

func (s *Store) WorkspaceExists(ctx context.Context, userID, id string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workspaces WHERE owner_user_id = $1 AND id = $2)`, userID, id).Scan(&exists)
	return exists, err
}

func (s *Store) RenameWorkspace(ctx context.Context, userID, id, title string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE workspaces SET title = $1 WHERE owner_user_id = $2 AND id = $3`, title, userID, id)
	if err != nil {
		return false, fmt.Errorf("rename workspace: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read renamed workspace count: %w", err)
	}
	return updated != 0, nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, userID, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin workspace deletion: %w", err)
	}
	defer tx.Rollback()
	var ownedID string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM workspaces WHERE owner_user_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&ownedID); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("verify workspace ownership: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM check_history WHERE workspace_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete workspace history: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE workspace_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete workspace connections: %w", err)
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE owner_user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return false, fmt.Errorf("delete workspace: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read deleted workspace count: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit workspace deletion: %w", err)
	}
	return deleted != 0, nil
}

type HistoryEntry struct {
	WorkspaceID  string    `json:"workspaceId,omitempty"`
	ID           int64     `json:"id"`
	RunID        string    `json:"runId"`
	ConnectionID string    `json:"connectionId,omitempty"`
	Label        string    `json:"label"`
	Host         string    `json:"host"`
	Check        string    `json:"check"`
	Output       string    `json:"output"`
	Error        string    `json:"error,omitempty"`
	Success      bool      `json:"success"`
	Truncated    bool      `json:"truncated,omitempty"`
	DurationMS   int64     `json:"durationMs"`
	CreatedAt    time.Time `json:"createdAt"`
}

func Open(ctx context.Context, dataSource string) (*Store, error) {
	db, err := sql.Open("postgres", dataSource)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	store := &Store{db: db}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize PostgreSQL schema: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) ListConnections(ctx context.Context, workspaceID string) ([]sshcheck.Connection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, label, host, username, port, command
		FROM connections WHERE workspace_id = $1
		ORDER BY created_at, id
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("query connections: %w", err)
	}
	defer rows.Close()

	connections := make([]sshcheck.Connection, 0)
	for rows.Next() {
		var connection sshcheck.Connection
		if err := rows.Scan(
			&connection.ID, &connection.Label, &connection.Host, &connection.Username,
			&connection.Port, &connection.Command,
		); err != nil {
			return nil, fmt.Errorf("read connection: %w", err)
		}
		connections = append(connections, connection)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connections: %w", err)
	}
	return connections, nil
}

func (s *Store) AddConnection(ctx context.Context, workspaceID string, connection sshcheck.Connection) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO connections (id, workspace_id, label, host, username, port, command)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, connection.ID, workspaceID, connection.Label, connection.Host, connection.Username, connection.Port, connection.Command)
	if err != nil {
		return fmt.Errorf("insert connection: %w", err)
	}
	return nil
}

func (s *Store) SaveConnectionPassword(ctx context.Context, id string, encryptedPassword []byte) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE connections SET password_encrypted = $1 WHERE id = $2
	`, encryptedPassword, id)
	if err != nil {
		return false, fmt.Errorf("save encrypted SSH password: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read updated connection count: %w", err)
	}
	return affected != 0, nil
}

func (s *Store) ListConnectionPasswords(ctx context.Context) (map[string][]byte, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, password_encrypted FROM connections WHERE password_encrypted IS NOT NULL
	`)
	if err != nil {
		return nil, fmt.Errorf("query encrypted SSH passwords: %w", err)
	}
	defer rows.Close()

	passwords := make(map[string][]byte)
	for rows.Next() {
		var id string
		var password []byte
		if err := rows.Scan(&id, &password); err != nil {
			return nil, fmt.Errorf("read encrypted SSH password: %w", err)
		}
		passwords[id] = password
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate encrypted SSH passwords: %w", err)
	}
	return passwords, nil
}

func (s *Store) UpdateConnectionCommand(ctx context.Context, workspaceID, id, command string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE connections SET command = $1 WHERE workspace_id = $2 AND id = $3
	`, command, workspaceID, id)
	if err != nil {
		return false, fmt.Errorf("update connection command: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read updated connection count: %w", err)
	}
	return affected != 0, nil
}

func (s *Store) UpdateConnection(ctx context.Context, workspaceID string, connection sshcheck.Connection, encryptedPassword []byte, updatePassword bool) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE connections
		SET label = $1, host = $1, username = $2, port = $3, command = $4,
		    password_encrypted = CASE WHEN $5 THEN $6 ELSE password_encrypted END
		WHERE workspace_id = $7 AND id = $8
	`, connection.Label, connection.Username, connection.Port, connection.Command,
		updatePassword, encryptedPassword, workspaceID, connection.ID)
	if err != nil {
		return false, fmt.Errorf("update connection: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read updated connection count: %w", err)
	}
	return updated != 0, nil
}

func (s *Store) DeleteConnection(ctx context.Context, workspaceID, id string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM connections WHERE workspace_id = $1 AND id = $2`, workspaceID, id)
	if err != nil {
		return false, fmt.Errorf("delete connection: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read deleted connection count: %w", err)
	}
	return affected != 0, nil
}

func (s *Store) SaveHistory(ctx context.Context, entries []HistoryEntry) error {
	if len(entries) == 0 {
		return nil
	}
	const fieldsPerEntry = 11
	var query strings.Builder
	query.WriteString(`INSERT INTO check_history (
		workspace_id, run_id, connection_id, label, host, check_name, output,
		error, success, truncated, duration_ms
	) VALUES `)
	query.Grow(len(entries) * 64)
	args := make([]interface{}, 0, len(entries)*fieldsPerEntry)

	for index, entry := range entries {
		if index > 0 {
			query.WriteByte(',')
		}
		firstArg := index*fieldsPerEntry + 1
		fmt.Fprintf(&query, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			firstArg, firstArg+1, firstArg+2, firstArg+3, firstArg+4, firstArg+5,
			firstArg+6, firstArg+7, firstArg+8, firstArg+9, firstArg+10,
		)
		args = append(args,
			entry.WorkspaceID, entry.RunID, entry.ConnectionID, entry.Label, entry.Host,
			entry.Check, entry.Output, entry.Error, entry.Success, entry.Truncated, entry.DurationMS,
		)
	}
	if _, err := s.db.ExecContext(ctx, query.String(), args...); err != nil {
		return fmt.Errorf("insert check history: %w", err)
	}
	return nil
}

func (s *Store) CountHistory(ctx context.Context, workspaceID string) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM check_history WHERE workspace_id = $1`, workspaceID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count check history: %w", err)
	}
	return count, nil
}

func (s *Store) ListHistory(ctx context.Context, workspaceID string, limit, offset int) ([]HistoryEntry, error) {
	if limit < 1 || limit > 100 {
		limit = 15
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, run_id, COALESCE(connection_id, ''), label, host, check_name,
		       output, error, success, truncated, duration_ms, created_at
		FROM check_history WHERE workspace_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, workspaceID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query check history: %w", err)
	}
	defer rows.Close()

	entries := make([]HistoryEntry, 0)
	for rows.Next() {
		var entry HistoryEntry
		if err := rows.Scan(
			&entry.ID, &entry.WorkspaceID, &entry.RunID, &entry.ConnectionID, &entry.Label, &entry.Host,
			&entry.Check, &entry.Output, &entry.Error, &entry.Success, &entry.Truncated,
			&entry.DurationMS, &entry.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("read check history: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate check history: %w", err)
	}
	return entries, nil
}

func (s *Store) DeleteHistory(ctx context.Context, workspaceID, period string) (int64, error) {
	query := ""
	switch period {
	case "hour":
		query = `DELETE FROM check_history WHERE workspace_id = $1 AND created_at >= NOW() - INTERVAL '1 hour'`
	case "today":
		query = `DELETE FROM check_history WHERE workspace_id = $1 AND created_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Bangkok') AT TIME ZONE 'Asia/Bangkok')`
	case "3days":
		query = `DELETE FROM check_history WHERE workspace_id = $1 AND created_at >= NOW() - INTERVAL '3 days'`
	case "7days":
		query = `DELETE FROM check_history WHERE workspace_id = $1 AND created_at >= NOW() - INTERVAL '7 days'`
	case "all":
		query = `DELETE FROM check_history WHERE workspace_id = $1`
	default:
		return 0, fmt.Errorf("invalid history deletion period")
	}
	result, err := s.db.ExecContext(ctx, query, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("delete check history: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read deleted history count: %w", err)
	}
	return deleted, nil
}

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema transaction: %w", err)
	}
	defer tx.Rollback()

	statements := []string{
		`CREATE TABLE IF NOT EXISTS workspaces (
			id TEXT PRIMARY KEY,
			title VARCHAR(80) NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS app_settings (
			setting_key TEXT PRIMARY KEY,
			setting_value TEXT NOT NULL
		)`,
		`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM app_settings WHERE setting_key = 'default_workspace_seeded') THEN
				INSERT INTO workspaces (id, title) VALUES ('default', 'Default workspace') ON CONFLICT (id) DO NOTHING;
				INSERT INTO app_settings (setting_key, setting_value) VALUES ('default_workspace_seeded', 'true') ON CONFLICT (setting_key) DO NOTHING;
			END IF;
		END $$`,
		`CREATE TABLE IF NOT EXISTS connections (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT 'default' REFERENCES workspaces(id),
			label VARCHAR(60) NOT NULL,
			host VARCHAR(253) NOT NULL,
			username VARCHAR(64) NOT NULL DEFAULT '',
			port INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
			command TEXT NOT NULL DEFAULT 'hostname',
			password_encrypted BYTEA,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE connections
			ADD COLUMN IF NOT EXISTS command TEXT NOT NULL DEFAULT 'hostname'`,
		`ALTER TABLE connections
			ADD COLUMN IF NOT EXISTS password_encrypted BYTEA`,
		`ALTER TABLE connections ADD COLUMN IF NOT EXISTS workspace_id TEXT`,
		`UPDATE connections SET workspace_id = 'default' WHERE workspace_id IS NULL`,
		`ALTER TABLE connections ALTER COLUMN workspace_id SET NOT NULL`,
		`ALTER TABLE connections ALTER COLUMN workspace_id SET DEFAULT 'default'`,
		`DO $$ BEGIN ALTER TABLE connections ADD CONSTRAINT connections_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id); EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
		`CREATE TABLE IF NOT EXISTS check_history (
			id BIGSERIAL PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT 'default' REFERENCES workspaces(id),
			run_id TEXT NOT NULL,
			connection_id TEXT NOT NULL,
			label VARCHAR(60) NOT NULL,
			host VARCHAR(253) NOT NULL,
			check_name TEXT NOT NULL,
			output TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			success BOOLEAN NOT NULL,
			truncated BOOLEAN NOT NULL DEFAULT FALSE,
			duration_ms BIGINT NOT NULL CHECK (duration_ms >= 0),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE check_history ADD COLUMN IF NOT EXISTS workspace_id TEXT`,
		`UPDATE check_history SET workspace_id = 'default' WHERE workspace_id IS NULL`,
		`ALTER TABLE check_history ALTER COLUMN workspace_id SET NOT NULL`,
		`ALTER TABLE check_history ALTER COLUMN workspace_id SET DEFAULT 'default'`,
		`DO $$ BEGIN ALTER TABLE check_history ADD CONSTRAINT check_history_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id); EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
		`ALTER TABLE connections ALTER COLUMN command TYPE TEXT`,
		`ALTER TABLE check_history ALTER COLUMN check_name TYPE TEXT`,
		`ALTER TABLE check_history DROP CONSTRAINT IF EXISTS check_history_check_name_check`,
		`CREATE INDEX IF NOT EXISTS check_history_created_at_idx ON check_history (created_at DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS check_history_workspace_created_idx ON check_history (workspace_id, created_at DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS check_history_run_id_idx ON check_history (run_id)`,
		`CREATE TABLE IF NOT EXISTS url_checker_urls (
			id BIGSERIAL PRIMARY KEY,
			url TEXT NOT NULL,
			position INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS url_check_history (
			id BIGSERIAL PRIMARY KEY,
			url TEXT NOT NULL,
			status_code INTEGER NOT NULL DEFAULT 0,
			success BOOLEAN NOT NULL,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS url_check_history_checked_at_idx ON url_check_history (checked_at DESC, id DESC)`,
		`CREATE TABLE IF NOT EXISTS app_users (
			id TEXT PRIMARY KEY,
			username VARCHAR(64) NOT NULL,
			password_salt BYTEA NOT NULL,
			password_hash BYTEA NOT NULL,
			is_admin BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS app_users_username_lower_idx ON app_users (LOWER(username))`,
		`CREATE TABLE IF NOT EXISTS user_module_grants (
			user_id TEXT NOT NULL REFERENCES app_users(id) ON DELETE CASCADE,
			module_key VARCHAR(64) NOT NULL CHECK (module_key IN ('monitoring-ssh', 'url-checker', 'dbeaver-connection')),
			PRIMARY KEY (user_id, module_key)
		)`,
		`CREATE TABLE IF NOT EXISTS auth_sessions (
			token_hash BYTEA PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES app_users(id) ON DELETE CASCADE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			expires_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS auth_sessions_expires_at_idx ON auth_sessions (expires_at)`,
		`ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS owner_user_id TEXT REFERENCES app_users(id)`,
		`ALTER TABLE url_checker_urls ADD COLUMN IF NOT EXISTS owner_user_id TEXT REFERENCES app_users(id)`,
		`ALTER TABLE url_check_history ADD COLUMN IF NOT EXISTS owner_user_id TEXT REFERENCES app_users(id)`,
		`CREATE INDEX IF NOT EXISTS workspaces_owner_idx ON workspaces (owner_user_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS url_checker_urls_owner_order_idx ON url_checker_urls (owner_user_id, position, id)`,
		`CREATE INDEX IF NOT EXISTS url_check_history_owner_checked_at_idx ON url_check_history (owner_user_id, checked_at DESC, id DESC)`,
		`CREATE TABLE IF NOT EXISTS db_connections (
			id TEXT PRIMARY KEY,
			name VARCHAR(80) NOT NULL,
			db_type VARCHAR(16) NOT NULL CHECK (db_type IN ('oracle', 'postgresql', 'mysql')),
			host VARCHAR(253) NOT NULL,
			port INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
			database_name VARCHAR(255) NOT NULL,
			username VARCHAR(128) NOT NULL,
			sql_text TEXT NOT NULL DEFAULT '',
			password_encrypted BYTEA NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE db_connections ADD COLUMN IF NOT EXISTS owner_user_id TEXT REFERENCES app_users(id)`,
		`CREATE INDEX IF NOT EXISTS db_connections_owner_created_idx ON db_connections (owner_user_id, created_at, id)`,
		`CREATE TABLE IF NOT EXISTS db_connection_queries (
			id BIGSERIAL PRIMARY KEY,
			connection_id TEXT NOT NULL REFERENCES db_connections(id) ON DELETE CASCADE,
			name VARCHAR(80) NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			sql_text TEXT NOT NULL DEFAULT '',
			position INTEGER NOT NULL DEFAULT 0,
			UNIQUE (connection_id, name)
		)`,
		`ALTER TABLE db_connection_queries ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS db_connection_queries_order_idx ON db_connection_queries (connection_id, position, id)`,
		`INSERT INTO db_connection_queries (connection_id, name, sql_text, position)
			SELECT c.id, 'Query 1', c.sql_text, 0 FROM db_connections c
			WHERE NOT EXISTS (SELECT 1 FROM db_connection_queries q WHERE q.connection_id = c.id)`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply schema statement: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema transaction: %w", err)
	}
	return nil
}

