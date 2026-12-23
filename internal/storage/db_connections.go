package storage

import (
	"context"
	"database/sql"
	"fmt"
)

type DBConnection struct {
	ID          string    `json:"id"`
	OwnerUserID string    `json:"-"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Database    string    `json:"database"`
	Username    string    `json:"username"`
	Queries     []DBQuery `json:"queries"`
	HasPassword bool      `json:"hasPassword"`
}

type DBQuery struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Query       string `json:"query"`
	Position    int    `json:"position"`
}

func (s *Store) ListDBConnections(ctx context.Context, ownerID string) ([]DBConnection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, db_type, host, port, database_name, username, password_encrypted IS NOT NULL
		FROM db_connections WHERE owner_user_id = $1 ORDER BY created_at, id
	`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("query database connections: %w", err)
	}
	defer rows.Close()

	connections := make([]DBConnection, 0)
	for rows.Next() {
		var connection DBConnection
		if err := rows.Scan(&connection.ID, &connection.Name, &connection.Type, &connection.Host,
			&connection.Port, &connection.Database, &connection.Username, &connection.HasPassword); err != nil {
			return nil, fmt.Errorf("read database connection: %w", err)
		}
		connections = append(connections, connection)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate database connections: %w", err)
	}
	rows.Close()
	queries, err := s.listAllDBQueries(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	queriesByConnection := make(map[string][]DBQuery, len(connections))
	for _, query := range queries {
		queriesByConnection[query.ConnectionID] = append(queriesByConnection[query.ConnectionID], query.DBQuery)
	}
	for index := range connections {
		connections[index].Queries = queriesByConnection[connections[index].ID]
	}
	return connections, nil
}

func (s *Store) ListDBConnectionPasswords(ctx context.Context) (map[string][]byte, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, password_encrypted FROM db_connections WHERE password_encrypted IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query database connection passwords: %w", err)
	}
	defer rows.Close()

	passwords := make(map[string][]byte)
	for rows.Next() {
		var id string
		var password []byte
		if err := rows.Scan(&id, &password); err != nil {
			return nil, fmt.Errorf("read database connection password: %w", err)
		}
		passwords[id] = password
	}
	return passwords, rows.Err()
}

func (s *Store) CreateDBConnection(ctx context.Context, ownerID string, connection DBConnection, encryptedPassword []byte, initial DBQuery) (DBQuery, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DBQuery{}, fmt.Errorf("begin database connection create: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO db_connections (id, name, db_type, host, port, database_name, username, sql_text, password_encrypted, owner_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, '', $8, $9)
	`, connection.ID, connection.Name, connection.Type, connection.Host, connection.Port,
		connection.Database, connection.Username, encryptedPassword, ownerID)
	if err != nil {
		return DBQuery{}, fmt.Errorf("insert database connection: %w", err)
	}
	var initialQuery DBQuery
	err = tx.QueryRowContext(ctx, `
		INSERT INTO db_connection_queries (connection_id, name, description, sql_text, position)
		VALUES ($1, $2, $3, $4, 0) RETURNING id, name, description, sql_text, position
	`, connection.ID, initial.Name, initial.Description, initial.Query).Scan(&initialQuery.ID, &initialQuery.Name, &initialQuery.Description, &initialQuery.Query, &initialQuery.Position)
	if err != nil {
		return DBQuery{}, fmt.Errorf("create initial SQL query: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return DBQuery{}, fmt.Errorf("commit database connection create: %w", err)
	}
	return initialQuery, nil
}

func (s *Store) UpdateDBConnection(ctx context.Context, ownerID string, connection DBConnection, encryptedPassword []byte, updatePassword bool) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE db_connections SET name = $1, db_type = $2, host = $3, port = $4,
			database_name = $5, username = $6,
			password_encrypted = CASE WHEN $7 THEN $8 ELSE password_encrypted END
		WHERE id = $9 AND owner_user_id = $10
	`, connection.Name, connection.Type, connection.Host, connection.Port, connection.Database,
		connection.Username, updatePassword, encryptedPassword, connection.ID, ownerID)
	if err != nil {
		return false, fmt.Errorf("update database connection: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read updated database connection count: %w", err)
	}
	return count > 0, nil
}

func (s *Store) DeleteDBConnection(ctx context.Context, ownerID, id string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM db_connections WHERE owner_user_id = $1 AND id = $2`, ownerID, id)
	if err != nil {
		return false, fmt.Errorf("delete database connection: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read deleted database connection count: %w", err)
	}
	return count > 0, nil
}

func (s *Store) GetDBConnection(ctx context.Context, ownerID, id string) (DBConnection, bool, error) {
	var connection DBConnection
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, db_type, host, port, database_name, username,
			password_encrypted IS NOT NULL
		FROM db_connections WHERE owner_user_id = $1 AND id = $2
	`, ownerID, id).Scan(&connection.ID, &connection.Name, &connection.Type, &connection.Host,
		&connection.Port, &connection.Database, &connection.Username, &connection.HasPassword)
	if err == sql.ErrNoRows {
		return DBConnection{}, false, nil
	}
	if err != nil {
		return DBConnection{}, false, fmt.Errorf("load database connection: %w", err)
	}
	return connection, true, nil
}

type dbQueryWithConnection struct {
	DBQuery
	ConnectionID string
}

func (s *Store) listAllDBQueries(ctx context.Context, ownerID string) ([]dbQueryWithConnection, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT q.id, q.connection_id, q.name, q.description, q.sql_text, q.position
		FROM db_connection_queries q JOIN db_connections c ON c.id = q.connection_id
		WHERE c.owner_user_id = $1 ORDER BY q.connection_id, q.position, q.id
	`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("query saved SQL queries: %w", err)
	}
	defer rows.Close()
	queries := make([]dbQueryWithConnection, 0)
	for rows.Next() {
		var query dbQueryWithConnection
		if err := rows.Scan(&query.ID, &query.ConnectionID, &query.Name, &query.Description, &query.Query, &query.Position); err != nil {
			return nil, fmt.Errorf("read saved SQL query: %w", err)
		}
		queries = append(queries, query)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate saved SQL queries: %w", err)
	}
	return queries, nil
}

func (s *Store) ListDBConnectionQueries(ctx context.Context, connectionID string) ([]DBQuery, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, sql_text, position FROM db_connection_queries
		WHERE connection_id = $1 ORDER BY position, id
	`, connectionID)
	if err != nil {
		return nil, fmt.Errorf("query connection SQL queries: %w", err)
	}
	defer rows.Close()
	queries := make([]DBQuery, 0)
	for rows.Next() {
		var query DBQuery
		if err := rows.Scan(&query.ID, &query.Name, &query.Description, &query.Query, &query.Position); err != nil {
			return nil, fmt.Errorf("read connection SQL query: %w", err)
		}
		queries = append(queries, query)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connection SQL queries: %w", err)
	}
	return queries, nil
}

func (s *Store) CreateDBQuery(ctx context.Context, connectionID string, query DBQuery) (DBQuery, error) {
	var created DBQuery
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO db_connection_queries (connection_id, name, description, sql_text, position)
		VALUES ($1, $2, $3, $4, (SELECT COALESCE(MAX(position), -1) + 1 FROM db_connection_queries WHERE connection_id = $1))
		RETURNING id, name, description, sql_text, position
	`, connectionID, query.Name, query.Description, query.Query).Scan(&created.ID, &created.Name, &created.Description, &created.Query, &created.Position)
	if err != nil {
		return DBQuery{}, fmt.Errorf("create SQL query: %w", err)
	}
	return created, nil
}

func (s *Store) GetDBQuery(ctx context.Context, connectionID string, id int64) (DBQuery, bool, error) {
	var query DBQuery
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, sql_text, position FROM db_connection_queries
		WHERE connection_id = $1 AND id = $2
	`, connectionID, id).Scan(&query.ID, &query.Name, &query.Description, &query.Query, &query.Position)
	if err == sql.ErrNoRows {
		return DBQuery{}, false, nil
	}
	if err != nil {
		return DBQuery{}, false, fmt.Errorf("load SQL query: %w", err)
	}
	return query, true, nil
}

func (s *Store) UpdateDBQuery(ctx context.Context, connectionID string, query DBQuery) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE db_connection_queries SET name = $1, description = $2, sql_text = $3
		WHERE connection_id = $4 AND id = $5
	`, query.Name, query.Description, query.Query, connectionID, query.ID)
	if err != nil {
		return false, fmt.Errorf("update SQL query: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read updated SQL query count: %w", err)
	}
	return count > 0, nil
}

func (s *Store) DeleteDBQuery(ctx context.Context, connectionID string, id int64) (deleted, isLast bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, false, fmt.Errorf("begin SQL query deletion: %w", err)
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT id FROM db_connections WHERE id = $1 FOR UPDATE`, connectionID).Scan(new(string)); err != nil {
		return false, false, fmt.Errorf("lock database connection for query deletion: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM db_connection_queries WHERE connection_id = $1`, connectionID).Scan(&count); err != nil {
		return false, false, fmt.Errorf("count connection queries: %w", err)
	}
	if count <= 1 {
		return false, true, nil
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM db_connection_queries WHERE connection_id = $1 AND id = $2`, connectionID, id)
	if err != nil {
		return false, false, fmt.Errorf("delete SQL query: %w", err)
	}
	deletedCount, err := result.RowsAffected()
	if err != nil {
		return false, false, fmt.Errorf("read deleted SQL query count: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, false, fmt.Errorf("commit SQL query deletion: %w", err)
	}
	return deletedCount > 0, false, nil
}

