package dbconsole

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"
	_ "github.com/sijms/go-ora/v2"

	"sshmonitor/internal/storage"
)

const (
	connectionTimeout = 8 * time.Second
	queryTimeout      = 30 * time.Second
	maxResultRows     = 200
	maxResultColumns  = 50
	maxResultBytes    = 1 << 20
	maxCellBytes      = 4096
)

type Result struct {
	Columns      []string   `json:"columns,omitempty"`
	Rows         [][]string `json:"rows,omitempty"`
	RowsAffected int64      `json:"rowsAffected,omitempty"`
	Truncated    bool       `json:"truncated,omitempty"`
}

func Test(ctx context.Context, connection storage.DBConnection, password string) error {
	db, err := open(connection, password)
	if err != nil {
		return err
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	return db.PingContext(pingCtx)
}

func Run(ctx context.Context, connection storage.DBConnection, password, query string) (Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Result{}, errors.New("SQL query tidak boleh kosong")
	}
	if len(query) > 64*1024 {
		return Result{}, errors.New("SQL query maksimal 64 KB")
	}
	db, err := open(connection, password)
	if err != nil {
		return Result{}, err
	}
	defer db.Close()

	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	if !returnsRows(query) {
		result, err := db.ExecContext(queryCtx, query)
		if err != nil {
			return Result{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return Result{}, err
		}
		return Result{RowsAffected: count}, nil
	}

	rows, err := db.QueryContext(queryCtx, query)
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return Result{}, err
	}
	if len(columns) > maxResultColumns {
		return Result{}, fmt.Errorf("hasil query melebihi batas %d kolom", maxResultColumns)
	}
	result := Result{Columns: columns, Rows: make([][]string, 0)}
	usedBytes := 0
	for rows.Next() {
		if len(result.Rows) >= maxResultRows {
			result.Truncated = true
			break
		}
		values := make([]interface{}, len(columns))
		destinations := make([]interface{}, len(columns))
		for index := range values {
			destinations[index] = &values[index]
		}
		if err := rows.Scan(destinations...); err != nil {
			return Result{}, err
		}
		row := make([]string, len(columns))
		for index, value := range values {
			row[index] = formatCell(value)
			if len(row[index]) > maxCellBytes {
				row[index] = row[index][:maxCellBytes] + "…"
				result.Truncated = true
			}
			usedBytes += len(row[index])
			if usedBytes > maxResultBytes {
				result.Truncated = true
				return result, nil
			}
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	return result, nil
}

func open(connection storage.DBConnection, password string) (*sql.DB, error) {
	var driver, dataSource string
	switch connection.Type {
	case "postgresql":
		driver = "postgres"
		endpoint := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(connection.Username, password),
			Host:   net.JoinHostPort(connection.Host, fmt.Sprint(connection.Port)),
			Path:   connection.Database,
		}
		query := endpoint.Query()
		query.Set("sslmode", "prefer")
		endpoint.RawQuery = query.Encode()
		dataSource = endpoint.String()
	case "mysql":
		configuration := mysql.NewConfig()
		configuration.User = connection.Username
		configuration.Passwd = password
		configuration.Net = "tcp"
		configuration.Addr = net.JoinHostPort(connection.Host, fmt.Sprint(connection.Port))
		configuration.DBName = connection.Database
		configuration.Timeout = connectionTimeout
		configuration.ReadTimeout = queryTimeout
		configuration.WriteTimeout = queryTimeout
		configuration.ParseTime = true
		driver = "mysql"
		dataSource = configuration.FormatDSN()
	case "oracle":
		driver = "oracle"
		endpoint := &url.URL{
			Scheme: "oracle",
			User:   url.UserPassword(connection.Username, password),
			Host:   net.JoinHostPort(connection.Host, fmt.Sprint(connection.Port)),
			Path:   connection.Database,
		}
		dataSource = endpoint.String()
	default:
		return nil, errors.New("jenis database tidak didukung")
	}
	db, err := sql.Open(driver, dataSource)
	if err != nil {
		return nil, fmt.Errorf("buat koneksi database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	db.SetConnMaxLifetime(time.Minute)
	return db, nil
}

func returnsRows(query string) bool {
	for {
		query = strings.TrimSpace(query)
		switch {
		case strings.HasPrefix(query, "--"):
			if newline := strings.IndexByte(query, '\n'); newline >= 0 {
				query = query[newline+1:]
				continue
			}
			return false
		case strings.HasPrefix(query, "/*"):
			if end := strings.Index(query, "*/"); end >= 0 {
				query = query[end+2:]
				continue
			}
			return false
		}
		break
	}
	fields := strings.Fields(strings.ToUpper(query))
	if len(fields) == 0 {
		return false
	}
	switch strings.Trim(fields[0], ";") {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "VALUES", "PRAGMA":
		return true
	default:
		return false
	}
}

func formatCell(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(typed)
	}
}
