package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"pulsecheck/backend/models"

	_ "modernc.org/sqlite"
)

var (
	ErrEmailExists = errors.New("an account with this email already exists")
	// ErrTooManyEndpoints is returned when an account has reached MaxEndpointsPerUser.
	ErrTooManyEndpoints = fmt.Errorf("an account can monitor at most %d endpoints", MaxEndpointsPerUser)
)

// MaxEndpointsPerUser keeps one account from using up all check capacity.
const MaxEndpointsPerUser = 100

// SQLiteStore persists accounts, endpoints, and individual health checks.
type SQLiteStore struct {
	db *sql.DB
}

func OpenSQLite(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &SQLiteStore{db: db}
	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure database: %w", err)
		}
	}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			password_hash BLOB NOT NULL,
			created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS endpoints (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			url TEXT NOT NULL,
			normalized_url TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'DOWN',
			status_code INTEGER,
			response_time INTEGER,
			last_checked TEXT,
			error TEXT NOT NULL DEFAULT '',
			interval_seconds INTEGER NOT NULL,
			timeout_seconds INTEGER NOT NULL,
			retries INTEGER NOT NULL,
			alert_webhook TEXT NOT NULL DEFAULT '',
			alert_email TEXT NOT NULL DEFAULT '',
			UNIQUE(user_id, normalized_url)
		);
		CREATE TABLE IF NOT EXISTS checks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			endpoint_id TEXT NOT NULL REFERENCES endpoints(id) ON DELETE CASCADE,
			status TEXT NOT NULL,
			status_code INTEGER,
			response_time INTEGER,
			checked_at TEXT NOT NULL,
			error TEXT NOT NULL DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS checks_endpoint_time ON checks(endpoint_id, checked_at DESC);
	`)
	if err != nil {
		return fmt.Errorf("create database schema: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateUser(user models.User) error {
	_, err := s.db.Exec(
		"INSERT INTO users (id, email, password_hash, created_at) VALUES (?, ?, ?, ?)",
		user.ID, strings.ToLower(strings.TrimSpace(user.Email)), user.PasswordHash, user.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrEmailExists
	}
	return err
}

func (s *SQLiteStore) FindUserByEmail(email string) (models.User, error) {
	return scanUser(s.db.QueryRow(
		"SELECT id, email, password_hash, created_at FROM users WHERE email = ?",
		strings.ToLower(strings.TrimSpace(email)),
	))
}

func (s *SQLiteStore) FindUserByID(id string) (models.User, error) {
	return scanUser(s.db.QueryRow(
		"SELECT id, email, password_hash, created_at FROM users WHERE id = ?", id,
	))
}

func scanUser(row interface{ Scan(...any) error }) (models.User, error) {
	var user models.User
	err := row.Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	return user, err
}

func (s *SQLiteStore) AddEndpoint(ep models.Endpoint) error {
	result, err := s.db.Exec(`
		INSERT INTO endpoints (
			id, user_id, name, url, normalized_url, status, interval_seconds,
			timeout_seconds, retries, alert_webhook, alert_email
		) SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		WHERE (SELECT COUNT(*) FROM endpoints WHERE user_id = ?) < ?`,
		ep.ID, ep.UserID, ep.Name, ep.URL, normalizeURL(ep.URL), models.StatusDOWN,
		ep.IntervalSeconds, ep.TimeoutSeconds, ep.Retries, ep.AlertWebhook, ep.AlertEmail,
		ep.UserID, MaxEndpointsPerUser,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrDuplicateURL
		}
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count == 0 {
		return ErrTooManyEndpoints
	}
	return nil
}

const endpointColumns = `id, user_id, name, url, status, status_code, response_time,
	last_checked, error, interval_seconds, timeout_seconds, retries, alert_webhook, alert_email`

func scanEndpoint(row interface{ Scan(...any) error }) (models.Endpoint, error) {
	var ep models.Endpoint
	var statusCode, responseTime sql.NullInt64
	var lastChecked sql.NullString
	err := row.Scan(
		&ep.ID, &ep.UserID, &ep.Name, &ep.URL, &ep.Status, &statusCode, &responseTime,
		&lastChecked, &ep.Error, &ep.IntervalSeconds, &ep.TimeoutSeconds, &ep.Retries,
		&ep.AlertWebhook, &ep.AlertEmail,
	)
	if err != nil {
		return models.Endpoint{}, err
	}
	if statusCode.Valid {
		value := int(statusCode.Int64)
		ep.StatusCode = &value
	}
	if responseTime.Valid {
		value := responseTime.Int64
		ep.ResponseTime = &value
	}
	if lastChecked.Valid {
		ep.LastChecked = &lastChecked.String
	}
	ep.History = []models.CheckRecord{}
	return ep, nil
}

func (s *SQLiteStore) GetEndpoint(userID, id string) (models.Endpoint, error) {
	ep, err := scanEndpoint(s.db.QueryRow(
		"SELECT "+endpointColumns+" FROM endpoints WHERE user_id = ? AND id = ?", userID, id,
	))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Endpoint{}, ErrNotFound
		}
		return models.Endpoint{}, err
	}
	endpoints := []models.Endpoint{ep}
	if err := s.loadMetrics(endpoints); err != nil {
		return models.Endpoint{}, err
	}
	return endpoints[0], nil
}

func (s *SQLiteStore) ListEndpoints(userID string) ([]models.Endpoint, error) {
	rows, err := s.db.Query("SELECT "+endpointColumns+" FROM endpoints WHERE user_id = ? ORDER BY rowid", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	endpoints := []models.Endpoint{}
	for rows.Next() {
		ep, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, ep)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.loadMetrics(endpoints); err != nil {
		return nil, err
	}
	return endpoints, nil
}

// ListScheduledEndpoints returns endpoint data for the background scheduler.
func (s *SQLiteStore) ListScheduledEndpoints() ([]models.Endpoint, error) {
	rows, err := s.db.Query("SELECT " + endpointColumns + " FROM endpoints")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	endpoints := []models.Endpoint{}
	for rows.Next() {
		ep, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, ep)
	}
	return endpoints, rows.Err()
}

func (s *SQLiteStore) loadMetrics(endpoints []models.Endpoint) error {
	if len(endpoints) == 0 {
		return nil
	}
	for i := range endpoints {
		var total, up int
		err := s.db.QueryRow(`
			SELECT COUNT(*), COALESCE(SUM(CASE WHEN status = 'UP' THEN 1 ELSE 0 END), 0)
			FROM checks WHERE endpoint_id = ? AND checked_at >= ?`,
			endpoints[i].ID, time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339Nano),
		).Scan(&total, &up)
		if err != nil {
			return err
		}
		if total > 0 {
			endpoints[i].Uptime = float64(up) * 100 / float64(total)
		}

		rows, err := s.db.Query(`
			SELECT id, status, status_code, response_time, checked_at, error
			FROM checks WHERE endpoint_id = ? ORDER BY id DESC LIMIT 30`, endpoints[i].ID)
		if err != nil {
			return err
		}
		history := []models.CheckRecord{}
		for rows.Next() {
			var check models.CheckRecord
			var statusCode, responseTime sql.NullInt64
			if err := rows.Scan(&check.ID, &check.Status, &statusCode, &responseTime, &check.CheckedAt, &check.Error); err != nil {
				rows.Close()
				return err
			}
			if statusCode.Valid {
				value := int(statusCode.Int64)
				check.StatusCode = &value
			}
			if responseTime.Valid {
				value := responseTime.Int64
				check.ResponseTime = &value
			}
			history = append(history, check)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		// The parent endpoint lookup enforces ownership before history is loaded.
		endpoints[i].History = history
	}
	return nil
}

func (s *SQLiteStore) UpdateEndpoint(userID string, ep models.Endpoint) error {
	result, err := s.db.Exec(`
		UPDATE endpoints SET name = ?, interval_seconds = ?, timeout_seconds = ?,
		retries = ?, alert_webhook = ?, alert_email = ?
		WHERE user_id = ? AND id = ?`,
		ep.Name, ep.IntervalSeconds, ep.TimeoutSeconds, ep.Retries,
		ep.AlertWebhook, ep.AlertEmail, userID, ep.ID,
	)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordCheck stores a result and reports whether it changed the endpoint's status.
// The old status is read in the same transaction, so two checks at the same moment cannot both report a change.
func (s *SQLiteStore) RecordCheck(userID, id string, result models.CheckResult) (models.Endpoint, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return models.Endpoint{}, false, err
	}
	defer tx.Rollback()
	var previous string
	var checkedBefore bool
	err = tx.QueryRow("SELECT status, last_checked IS NOT NULL FROM endpoints WHERE user_id = ? AND id = ?", userID, id).
		Scan(&previous, &checkedBefore)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Endpoint{}, false, ErrNotFound
	}
	if err != nil {
		return models.Endpoint{}, false, err
	}
	if _, err := tx.Exec(`
		UPDATE endpoints SET status = ?, status_code = ?, response_time = ?,
		last_checked = ?, error = ? WHERE user_id = ? AND id = ?`,
		result.Status, result.StatusCode, result.ResponseTime, result.LastChecked, result.Error, userID, id,
	); err != nil {
		return models.Endpoint{}, false, err
	}
	if _, err := tx.Exec(`
		INSERT INTO checks (endpoint_id, status, status_code, response_time, checked_at, error)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, result.Status, result.StatusCode, result.ResponseTime, result.LastChecked, result.Error,
	); err != nil {
		return models.Endpoint{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return models.Endpoint{}, false, err
	}
	updated, err := s.GetEndpoint(userID, id)
	return updated, checkedBefore && previous != result.Status, err
}

// PruneChecks deletes history older than the given time and returns how many rows were removed.
func (s *SQLiteStore) PruneChecks(before time.Time) (int64, error) {
	result, err := s.db.Exec("DELETE FROM checks WHERE checked_at < ?", before.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *SQLiteStore) GetHistory(userID, id string, limit int) ([]models.CheckRecord, error) {
	if _, err := s.GetEndpoint(userID, id); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.Query(`
		SELECT id, status, status_code, response_time, checked_at, error
		FROM checks WHERE endpoint_id = ? ORDER BY id DESC LIMIT ?`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []models.CheckRecord{}
	for rows.Next() {
		var check models.CheckRecord
		var statusCode, responseTime sql.NullInt64
		if err := rows.Scan(&check.ID, &check.Status, &statusCode, &responseTime, &check.CheckedAt, &check.Error); err != nil {
			return nil, err
		}
		if statusCode.Valid {
			value := int(statusCode.Int64)
			check.StatusCode = &value
		}
		if responseTime.Valid {
			value := responseTime.Int64
			check.ResponseTime = &value
		}
		history = append(history, check)
	}
	return history, rows.Err()
}

func (s *SQLiteStore) DeleteEndpoint(userID, id string) error {
	result, err := s.db.Exec("DELETE FROM endpoints WHERE user_id = ? AND id = ?", userID, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}
