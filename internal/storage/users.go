package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type User struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	IsAdmin   bool      `json:"isAdmin"`
	Modules   []string  `json:"modules"`
	CreatedAt time.Time `json:"createdAt"`
}

type UserCredential struct {
	User
	Salt []byte
	Hash []byte
}

func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM app_users)`).Scan(&exists)
	return exists, err
}

func (s *Store) BootstrapAdministrator(ctx context.Context, id, username string, salt, hash []byte) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin administrator bootstrap: %w", err)
	}
	defer tx.Rollback()
	var lockResult interface{}
	if err := tx.QueryRowContext(ctx, `SELECT pg_advisory_xact_lock(734622801)`).Scan(&lockResult); err != nil {
		return false, fmt.Errorf("lock administrator bootstrap: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_users`).Scan(&count); err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	created := false
	if count == 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_users (id, username, password_salt, password_hash, is_admin) VALUES ($1, $2, $3, $4, TRUE)`, id, username, salt, hash); err != nil {
			return false, fmt.Errorf("create initial administrator: %w", err)
		}
		created = true
	} else {
		if err := tx.QueryRowContext(ctx, `SELECT id FROM app_users ORDER BY created_at, id LIMIT 1`).Scan(&id); err != nil {
			return false, fmt.Errorf("find first user for existing configuration: %w", err)
		}
	}
	for _, table := range []string{"workspaces", "url_checker_urls", "url_check_history", "db_connections"} {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET owner_user_id = $1 WHERE owner_user_id IS NULL`, id); err != nil {
			return false, fmt.Errorf("assign existing %s to first user: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workspaces (id, title, owner_user_id)
		SELECT 'default-' || $1, 'Default workspace', $1
		WHERE NOT EXISTS (SELECT 1 FROM workspaces WHERE owner_user_id = $1)
		ON CONFLICT (id) DO NOTHING`, id); err != nil {
		return false, fmt.Errorf("create initial default workspace: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit initial user ownership: %w", err)
	}
	return created, nil
}

func (s *Store) FindUserByUsername(ctx context.Context, username string) (UserCredential, error) {
	var user UserCredential
	err := s.db.QueryRowContext(ctx, `SELECT id, username, password_salt, password_hash, is_admin, created_at FROM app_users WHERE LOWER(username) = LOWER($1)`, username).
		Scan(&user.ID, &user.Username, &user.Salt, &user.Hash, &user.IsAdmin, &user.CreatedAt)
	if err != nil {
		return UserCredential{}, err
	}
	user.Modules, err = s.userModules(ctx, user.ID)
	return user, err
}

func (s *Store) UserBySession(ctx context.Context, tokenHash []byte) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.is_admin, u.created_at FROM auth_sessions s JOIN app_users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > NOW()`, tokenHash).
		Scan(&user.ID, &user.Username, &user.IsAdmin, &user.CreatedAt)
	if err != nil {
		return User{}, err
	}
	user.Modules, err = s.userModules(ctx, user.ID)
	return user, err
}

func (s *Store) userModules(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT module_key FROM user_module_grants WHERE user_id = $1 ORDER BY module_key`, userID)
	if err != nil {
		return nil, fmt.Errorf("query module grants: %w", err)
	}
	defer rows.Close()
	modules := make([]string, 0, 3)
	for rows.Next() {
		var module string
		if err := rows.Scan(&module); err != nil {
			return nil, err
		}
		modules = append(modules, module)
	}
	return modules, rows.Err()
}

func (s *Store) CreateSession(ctx context.Context, userID string, tokenHash []byte, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO auth_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("create authentication session: %w", err)
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE expires_at <= NOW()`)
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, is_admin, created_at FROM app_users ORDER BY created_at, username`)
	if err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()
	users := make([]User, 0)
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Username, &user.IsAdmin, &user.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range users {
		users[i].Modules, err = s.userModules(ctx, users[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return users, nil
}

func (s *Store) CreateUser(ctx context.Context, actorID string, user User, workspaceID string, salt, hash []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lockResult interface{}
	if err := tx.QueryRowContext(ctx, `SELECT pg_advisory_xact_lock(734622801)`).Scan(&lockResult); err != nil {
		return fmt.Errorf("lock user creation: %w", err)
	}
	var actorIsAdmin bool
	if err := tx.QueryRowContext(ctx, `SELECT is_admin FROM app_users WHERE id = $1`, actorID).Scan(&actorIsAdmin); err != nil {
		return fmt.Errorf("verify administrator for user creation: %w", err)
	}
	if !actorIsAdmin {
		return fmt.Errorf("administrator required for user creation")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_users (id, username, password_salt, password_hash, is_admin) VALUES ($1, $2, $3, $4, $5)`, user.ID, user.Username, salt, hash, user.IsAdmin); err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workspaces (id, title, owner_user_id) VALUES ($1, 'Default workspace', $2)`, workspaceID, user.ID); err != nil {
		return fmt.Errorf("create user default workspace: %w", err)
	}
	if err := replaceUserModules(ctx, tx, user.ID, user.Modules); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit user creation: %w", err)
	}
	return nil
}

func (s *Store) FactoryReset(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin factory reset: %w", err)
	}
	defer tx.Rollback()
	var lockResult interface{}
	if err := tx.QueryRowContext(ctx, `SELECT pg_advisory_xact_lock(734622801)`).Scan(&lockResult); err != nil {
		return fmt.Errorf("lock factory reset: %w", err)
	}
	for _, table := range []string{
		"auth_sessions",
		"user_module_grants",
		"db_connection_queries",
		"db_connections",
		"check_history",
		"connections",
		"url_check_history",
		"url_checker_urls",
		"workspaces",
		"app_users",
	} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return fmt.Errorf("clear %s during factory reset: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit factory reset: %w", err)
	}
	return nil
}

func (s *Store) UpdateUser(ctx context.Context, user User, salt, hash []byte, updatePassword bool) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var result sql.Result
	if updatePassword {
		result, err = tx.ExecContext(ctx, `UPDATE app_users SET username = $1, is_admin = $2, password_salt = $3, password_hash = $4, updated_at = NOW() WHERE id = $5`, user.Username, user.IsAdmin, salt, hash, user.ID)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE app_users SET username = $1, is_admin = $2, updated_at = NOW() WHERE id = $3`, user.Username, user.IsAdmin, user.ID)
	}
	if err != nil {
		return false, fmt.Errorf("update user: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil || updated == 0 {
		return false, err
	}
	if err := replaceUserModules(ctx, tx, user.ID, user.Modules); err != nil {
		return false, err
	}
	if updatePassword {
		if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE user_id = $1`, user.ID); err != nil {
			return false, fmt.Errorf("revoke user sessions: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit user update: %w", err)
	}
	return true, nil
}

func replaceUserModules(ctx context.Context, tx *sql.Tx, userID string, modules []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_module_grants WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("remove old module grants: %w", err)
	}
	for _, module := range modules {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_module_grants (user_id, module_key) VALUES ($1, $2)`, userID, module); err != nil {
			return fmt.Errorf("save module grant: %w", err)
		}
	}
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin user deletion: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM check_history WHERE workspace_id IN (SELECT id FROM workspaces WHERE owner_user_id = $1)`, id); err != nil {
		return false, fmt.Errorf("delete user SSH history: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE workspace_id IN (SELECT id FROM workspaces WHERE owner_user_id = $1)`, id); err != nil {
		return false, fmt.Errorf("delete user SSH connections: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE owner_user_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete user workspaces: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM url_checker_urls WHERE owner_user_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete user saved URLs: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM url_check_history WHERE owner_user_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete user URL history: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM db_connections WHERE owner_user_id = $1`, id); err != nil {
		return false, fmt.Errorf("delete user database connections: %w", err)
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM app_users WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("delete user: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit user deletion: %w", err)
	}
	return deleted > 0, nil
}

func (s *Store) OwnedCredentialIDs(ctx context.Context, userID string) ([]string, []string, error) {
	sshRows, err := s.db.QueryContext(ctx, `SELECT c.id FROM connections c JOIN workspaces w ON w.id = c.workspace_id WHERE w.owner_user_id = $1`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("query user's SSH credentials: %w", err)
	}
	sshIDs := make([]string, 0)
	for sshRows.Next() {
		var id string
		if err := sshRows.Scan(&id); err != nil {
			sshRows.Close()
			return nil, nil, err
		}
		sshIDs = append(sshIDs, id)
	}
	if err := sshRows.Err(); err != nil {
		sshRows.Close()
		return nil, nil, err
	}
	sshRows.Close()
	dbRows, err := s.db.QueryContext(ctx, `SELECT id FROM db_connections WHERE owner_user_id = $1`, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("query user's database credentials: %w", err)
	}
	dbIDs := make([]string, 0)
	for dbRows.Next() {
		var id string
		if err := dbRows.Scan(&id); err != nil {
			dbRows.Close()
			return nil, nil, err
		}
		dbIDs = append(dbIDs, id)
	}
	if err := dbRows.Err(); err != nil {
		dbRows.Close()
		return nil, nil, err
	}
	return sshIDs, dbIDs, dbRows.Close()
}

