package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sshmonitor/internal/dbconsole"
	"sshmonitor/internal/sshcheck"
	"sshmonitor/internal/storage"
)

const maxDBConnections = 100

type dbConnectionRequest struct {
	Name                    string `json:"name"`
	Type                    string `json:"type"`
	Host                    string `json:"host"`
	Port                    int    `json:"port"`
	Database                string `json:"database"`
	Username                string `json:"username"`
	Password                string `json:"password"`
	InitialQueryID          int64  `json:"initialQueryId"`
	InitialQueryName        string `json:"initialQueryName"`
	InitialQueryDescription string `json:"initialQueryDescription"`
	InitialQuery            string `json:"initialQuery"`
}

type dbQueryRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Query       string `json:"query"`
}

func (s *Server) handleDBConnections(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		connections, err := s.db.ListDBConnections(r.Context(), requestUserID(r))
		if err != nil {
			log.Printf("list database connections: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load database connections")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"connections": connections})
	case http.MethodPost:
		var request dbConnectionRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		connection, err := validateDBConnection(request)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		initialQuery := storage.DBQuery{Name: strings.TrimSpace(request.InitialQueryName), Description: strings.TrimSpace(request.InitialQueryDescription), Query: request.InitialQuery}
		if initialQuery.Name == "" {
			initialQuery.Name = "Query 1"
		}
		if err := validateDBQuery(initialQuery); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := sshcheck.ValidatePassword(request.Password); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		connections, err := s.db.ListDBConnections(r.Context(), requestUserID(r))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not check connection limit")
			return
		}
		if len(connections) >= maxDBConnections {
			writeError(w, http.StatusConflict, "database connection limit reached")
			return
		}
		connection.ID, err = newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create connection ID")
			return
		}
		encryptedPassword, err := s.passwordCipher.encrypt(request.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not secure database password")
			return
		}
		initialQuery, err = s.db.CreateDBConnection(r.Context(), requestUserID(r), connection, encryptedPassword, initialQuery)
		if err != nil {
			log.Printf("create database connection: %v", err)
			writeError(w, http.StatusInternalServerError, "could not save database connection")
			return
		}
		s.credentialsMu.Lock()
		s.dbPasswords[connection.ID] = request.Password
		s.credentialsMu.Unlock()
		connection.HasPassword = true
		connection.Queries = []storage.DBQuery{initialQuery}
		writeJSON(w, http.StatusCreated, connection)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleDBConnection(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/db-connections/")
	parts := strings.Split(path, "/")
	if len(parts) < 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	if parts[0] == "test" && len(parts) == 1 {
		s.handleDBConnectionFormTest(w, r)
		return
	}
	connection, exists, err := s.db.GetDBConnection(r.Context(), requestUserID(r), parts[0])
	if err != nil {
		log.Printf("load database connection: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load database connection")
		return
	}
	if !exists {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "test" {
		s.handleDBConnectionTest(w, r, connection)
		return
	}
	if len(parts) == 2 && parts[1] == "credentials" {
		s.handleDBConnectionCredentials(w, r, connection)
		return
	}
	if len(parts) >= 2 && parts[1] == "queries" {
		s.handleDBQueries(w, r, connection, parts[2:])
		return
	}
	if len(parts) != 1 {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var request dbConnectionRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		updated, err := validateDBConnection(request)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		updated.ID = connection.ID
		var initialQuery *storage.DBQuery
		if request.InitialQueryID > 0 {
			query, exists, err := s.db.GetDBQuery(r.Context(), connection.ID, request.InitialQueryID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not load initial SQL query")
				return
			}
			if !exists {
				http.NotFound(w, r)
				return
			}
			query.Name = strings.TrimSpace(request.InitialQueryName)
			query.Description = strings.TrimSpace(request.InitialQueryDescription)
			query.Query = request.InitialQuery
			if err := validateDBQuery(query); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			existing, err := s.db.ListDBConnectionQueries(r.Context(), connection.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not check existing query names")
				return
			}
			for _, item := range existing {
				if item.ID != query.ID && item.Name == query.Name {
					writeError(w, http.StatusConflict, "nama query sudah digunakan pada koneksi ini")
					return
				}
			}
			initialQuery = &query
		}
		updatePassword := request.Password != ""
		var encryptedPassword []byte
		if updatePassword {
			if err := sshcheck.ValidatePassword(request.Password); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			var err error
			encryptedPassword, err = s.passwordCipher.encrypt(request.Password)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not secure database password")
				return
			}
		} else if !connection.HasPassword {
			writeError(w, http.StatusBadRequest, "database password is required")
			return
		}
		if initialQuery != nil {
			if _, err := s.db.UpdateDBQuery(r.Context(), connection.ID, *initialQuery); err != nil {
				writeError(w, http.StatusInternalServerError, "could not save initial SQL query")
				return
			}
		}
		saved, err := s.db.UpdateDBConnection(r.Context(), requestUserID(r), updated, encryptedPassword, updatePassword)
		if err != nil {
			log.Printf("update database connection: %v", err)
			writeError(w, http.StatusInternalServerError, "could not update database connection")
			return
		}
		if !saved {
			http.NotFound(w, r)
			return
		}
		if updatePassword {
			s.credentialsMu.Lock()
			s.dbPasswords[connection.ID] = request.Password
			s.credentialsMu.Unlock()
		}
		updated.HasPassword = true
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		deleted, err := s.db.DeleteDBConnection(r.Context(), requestUserID(r), connection.ID)
		if err != nil {
			log.Printf("delete database connection: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete database connection")
			return
		}
		if !deleted {
			http.NotFound(w, r)
			return
		}
		s.credentialsMu.Lock()
		delete(s.dbPasswords, connection.ID)
		s.credentialsMu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleDBConnectionFormTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request dbConnectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	connection, err := validateDBConnection(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if request.Password == "" {
		writeError(w, http.StatusBadRequest, "database password is required to test this connection")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := dbconsole.Test(ctx, connection, request.Password); err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

func (s *Server) handleDBConnectionCredentials(w http.ResponseWriter, r *http.Request, connection storage.DBConnection) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	password, ok := s.databasePassword(connection.ID)
	if !ok {
		writeError(w, http.StatusNotFound, "database password is unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"password": password})
}

func (s *Server) handleDBConnectionTest(w http.ResponseWriter, r *http.Request, connection storage.DBConnection) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	password, ok := s.databasePassword(connection.ID)
	if !ok {
		writeError(w, http.StatusBadRequest, "database password is unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := dbconsole.Test(ctx, connection, password); err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

func (s *Server) handleDBQueries(w http.ResponseWriter, r *http.Request, connection storage.DBConnection, path []string) {
	if len(path) == 0 {
		switch r.Method {
		case http.MethodGet:
			queries, err := s.db.ListDBConnectionQueries(r.Context(), connection.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not load saved queries")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{"queries": queries})
		case http.MethodPost:
			var request dbQueryRequest
			if !decodeJSON(w, r, &request) {
				return
			}
			query := storage.DBQuery{Name: strings.TrimSpace(request.Name), Description: strings.TrimSpace(request.Description), Query: request.Query}
			if err := validateDBQuery(query); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			existing, err := s.db.ListDBConnectionQueries(r.Context(), connection.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not check existing query names")
				return
			}
			for _, item := range existing {
				if item.Name == query.Name {
					writeError(w, http.StatusConflict, "nama query sudah digunakan pada koneksi ini")
					return
				}
			}
			created, err := s.db.CreateDBQuery(r.Context(), connection.ID, query)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not create query")
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			methodNotAllowed(w)
		}
		return
	}

	queryID, err := strconv.ParseInt(path[0], 10, 64)
	if err != nil || queryID < 1 {
		http.NotFound(w, r)
		return
	}
	query, exists, err := s.db.GetDBQuery(r.Context(), connection.ID, queryID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load SQL query")
		return
	}
	if !exists {
		http.NotFound(w, r)
		return
	}
	if len(path) == 2 && path[1] == "run" {
		s.handleDBQueryRun(w, r, connection, query)
		return
	}
	if len(path) != 1 {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPut:
		var request dbQueryRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		query.Name = strings.TrimSpace(request.Name)
		query.Description = strings.TrimSpace(request.Description)
		query.Query = request.Query
		if err := validateDBQuery(query); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing, err := s.db.ListDBConnectionQueries(r.Context(), connection.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not check existing query names")
			return
		}
		for _, item := range existing {
			if item.ID != query.ID && item.Name == query.Name {
				writeError(w, http.StatusConflict, "nama query sudah digunakan pada koneksi ini")
				return
			}
		}
		updated, err := s.db.UpdateDBQuery(r.Context(), connection.ID, query)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save SQL query")
			return
		}
		if !updated {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, query)
	case http.MethodDelete:
		deleted, isLast, err := s.db.DeleteDBQuery(r.Context(), connection.ID, queryID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not delete SQL query")
			return
		}
		if isLast {
			writeError(w, http.StatusConflict, "setiap koneksi harus memiliki minimal satu query")
			return
		}
		if !deleted {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleDBQueryRun(w http.ResponseWriter, r *http.Request, connection storage.DBConnection, query storage.DBQuery) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request dbQueryRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	query.Name = strings.TrimSpace(request.Name)
	query.Description = strings.TrimSpace(request.Description)
	query.Query = request.Query
	if err := validateDBQuery(query); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	password, ok := s.databasePassword(connection.ID)
	if !ok {
		writeError(w, http.StatusBadRequest, "database password is unavailable")
		return
	}
	existing, err := s.db.ListDBConnectionQueries(r.Context(), connection.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check existing query names")
		return
	}
	for _, item := range existing {
		if item.ID != query.ID && item.Name == query.Name {
			writeError(w, http.StatusConflict, "nama query sudah digunakan pada koneksi ini")
			return
		}
	}
	if _, err := s.db.UpdateDBQuery(r.Context(), connection.ID, query); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save SQL query")
		return
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	result, err := dbconsole.Run(ctx, connection, password, query.Query)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": false, "error": err.Error(), "durationMs": time.Since(started).Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true, "durationMs": time.Since(started).Milliseconds(), "result": result,
	})
}

func validateDBQuery(query storage.DBQuery) error {
	if query.Name == "" || len([]rune(query.Name)) > 80 {
		return errors.New("nama query harus 1 sampai 80 karakter")
	}
	if len([]rune(query.Description)) > 2000 {
		return errors.New("deskripsi query maksimal 2000 karakter")
	}
	if len(query.Query) > 64*1024 {
		return errors.New("SQL query maksimal 64 KB")
	}
	return nil
}

func (s *Server) databasePassword(id string) (string, bool) {
	s.credentialsMu.RLock()
	defer s.credentialsMu.RUnlock()
	password, ok := s.dbPasswords[id]
	return password, ok && password != ""
}

func validateDBConnection(request dbConnectionRequest) (storage.DBConnection, error) {
	connection := storage.DBConnection{
		Name: strings.TrimSpace(request.Name), Type: strings.TrimSpace(strings.ToLower(request.Type)),
		Host: strings.TrimSpace(request.Host), Port: request.Port,
		Database: strings.TrimSpace(request.Database), Username: strings.TrimSpace(request.Username),
	}
	if connection.Name == "" || len([]rune(connection.Name)) > 80 {
		return storage.DBConnection{}, errors.New("nama koneksi harus 1 sampai 80 karakter")
	}
	switch connection.Type {
	case "oracle":
		if connection.Port == 0 {
			connection.Port = 1521
		}
	default:
		return storage.DBConnection{}, errors.New("pilih Oracle")
	}
	if connection.Host == "" || len(connection.Host) > 253 || strings.ContainsAny(connection.Host, " \t\r\n") {
		return storage.DBConnection{}, errors.New("host database tidak valid")
	}
	if connection.Database == "" || len(connection.Database) > 255 {
		return storage.DBConnection{}, errors.New("database atau service name wajib diisi")
	}
	if connection.Username == "" || len(connection.Username) > 128 {
		return storage.DBConnection{}, errors.New("username wajib diisi (maksimal 128 karakter)")
	}
	if connection.Port < 1 || connection.Port > 65535 {
		return storage.DBConnection{}, errors.New("port harus antara 1 dan 65535")
	}
	return connection, nil
}

