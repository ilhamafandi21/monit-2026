package storage

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type URLCheckHistory struct {
	ID         int64     `json:"id"`
	URL        string    `json:"url"`
	StatusCode int       `json:"statusCode"`
	Success    bool      `json:"success"`
	DurationMS int64     `json:"durationMs"`
	Error      string    `json:"error,omitempty"`
	CheckedAt  time.Time `json:"checkedAt"`
}

func (s *Store) ReplaceURLs(ctx context.Context, ownerID string, urls []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin URL list update: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM url_checker_urls WHERE owner_user_id = $1`, ownerID); err != nil {
		return fmt.Errorf("clear saved URLs: %w", err)
	}
	if len(urls) > 0 {
		var query strings.Builder
		query.WriteString(`INSERT INTO url_checker_urls (owner_user_id, url, position) VALUES `)
		query.Grow(len(urls) * 16)
		args := make([]interface{}, 0, len(urls)*3)
		for index, value := range urls {
			if index > 0 {
				query.WriteByte(',')
			}
			firstArg := index*3 + 1
			fmt.Fprintf(&query, "($%d,$%d,$%d)", firstArg, firstArg+1, firstArg+2)
			args = append(args, ownerID, value, index)
		}
		if _, err := tx.ExecContext(ctx, query.String(), args...); err != nil {
			return fmt.Errorf("save URLs: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit URL list update: %w", err)
	}
	return nil
}

func (s *Store) ListURLs(ctx context.Context, ownerID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT url FROM url_checker_urls WHERE owner_user_id = $1 ORDER BY position, id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("query saved URLs: %w", err)
	}
	defer rows.Close()

	urls := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, fmt.Errorf("read saved URL: %w", err)
		}
		urls = append(urls, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate saved URLs: %w", err)
	}
	return urls, nil
}

func (s *Store) SaveURLHistory(ctx context.Context, ownerID string, entries []URLCheckHistory) error {
	if len(entries) == 0 {
		return nil
	}
	var query strings.Builder
	query.WriteString(`INSERT INTO url_check_history (owner_user_id, url, status_code, success, duration_ms, error, checked_at) VALUES `)
	query.Grow(len(entries) * 40)
	args := make([]interface{}, 0, len(entries)*7)
	for index, entry := range entries {
		if index > 0 {
			query.WriteByte(',')
		}
		firstArg := index*7 + 1
		fmt.Fprintf(&query, "($%d,$%d,$%d,$%d,$%d,$%d,$%d)", firstArg, firstArg+1, firstArg+2, firstArg+3, firstArg+4, firstArg+5, firstArg+6)
		args = append(args, ownerID, entry.URL, entry.StatusCode, entry.Success, entry.DurationMS, entry.Error, entry.CheckedAt)
	}
	if _, err := s.db.ExecContext(ctx, query.String(), args...); err != nil {
		return fmt.Errorf("save URL check history: %w", err)
	}
	return nil
}

func (s *Store) CountURLHistory(ctx context.Context, ownerID string) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM url_check_history WHERE owner_user_id = $1`, ownerID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count URL check history: %w", err)
	}
	return count, nil
}

func (s *Store) ListURLHistory(ctx context.Context, ownerID string, limit, offset int) ([]URLCheckHistory, error) {
	if limit < 1 || limit > 100 {
		limit = 15
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, url, status_code, success, duration_ms, error, checked_at
		FROM url_check_history WHERE owner_user_id = $1 ORDER BY checked_at DESC, id DESC LIMIT $2 OFFSET $3
	`, ownerID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query URL check history: %w", err)
	}
	defer rows.Close()

	entries := make([]URLCheckHistory, 0)
	for rows.Next() {
		var entry URLCheckHistory
		if err := rows.Scan(&entry.ID, &entry.URL, &entry.StatusCode, &entry.Success, &entry.DurationMS, &entry.Error, &entry.CheckedAt); err != nil {
			return nil, fmt.Errorf("read URL check history: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate URL check history: %w", err)
	}
	return entries, nil
}

func (s *Store) DeleteURLHistory(ctx context.Context, ownerID, period string) (int64, error) {
	query := ""
	switch period {
	case "hour":
		query = `DELETE FROM url_check_history WHERE owner_user_id = $1 AND checked_at >= NOW() - INTERVAL '1 hour'`
	case "today":
		query = `DELETE FROM url_check_history WHERE owner_user_id = $1 AND checked_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Bangkok') AT TIME ZONE 'Asia/Bangkok')`
	case "3days":
		query = `DELETE FROM url_check_history WHERE owner_user_id = $1 AND checked_at >= NOW() - INTERVAL '3 days'`
	case "7days":
		query = `DELETE FROM url_check_history WHERE owner_user_id = $1 AND checked_at >= NOW() - INTERVAL '7 days'`
	case "all":
		query = `DELETE FROM url_check_history WHERE owner_user_id = $1`
	default:
		return 0, fmt.Errorf("invalid URL history deletion period")
	}
	result, err := s.db.ExecContext(ctx, query, ownerID)
	if err != nil {
		return 0, fmt.Errorf("delete URL check history: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read deleted URL history count: %w", err)
	}
	return deleted, nil
}

