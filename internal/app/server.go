package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"sshmonitor/internal/sshcheck"
	"sshmonitor/internal/storage"
)

//go:embed web/*
var webFiles embed.FS

const maxConnections = 100
const maxJSONBodyBytes = 256 * 1024

type Server struct {
	db               *storage.Store
	passwordCipher   *credentialCipher
	credentialsMu    sync.RWMutex
	sessionPasswords map[string]string
	dbPasswords      map[string]string
	handler          http.Handler
}

type connectionResponse struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Host        string `json:"host"`
	Username    string `json:"username"`
	Port        int    `json:"port"`
	Command     string `json:"command"`
	HasPassword bool   `json:"hasPassword"`
}

func New(db *storage.Store) (*Server, error) {
	if db == nil {
		return nil, errors.New("PostgreSQL store is required")
	}
	if err := sshcheck.IsSSHAvailable(); err != nil {
		return nil, err
	}
	cipher, err := newCredentialCipher(os.Getenv("SSH_PASSWORD_KEY_FILE"))
	if err != nil {
		return nil, err
	}
	server := &Server{
		db: db, passwordCipher: cipher,
		sessionPasswords: make(map[string]string), dbPasswords: make(map[string]string),
	}
	encryptedPasswords, err := db.ListConnectionPasswords(context.Background())
	if err != nil {
		return nil, err
	}
	for id, encrypted := range encryptedPasswords {
		password, err := cipher.decrypt(encrypted)
		if err != nil {
			return nil, fmt.Errorf("load saved password for connection %s: %w", id, err)
		}
		server.sessionPasswords[id] = password
	}
	databasePasswords, err := db.ListDBConnectionPasswords(context.Background())
	if err != nil {
		return nil, err
	}
	for id, encrypted := range databasePasswords {
		password, err := cipher.decrypt(encrypted)
		if err != nil {
			return nil, fmt.Errorf("load saved database password for connection %s: %w", id, err)
		}
		server.dbPasswords[id] = password
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", server.handleIndex)
	staticFiles, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("load web assets: %w", err)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.FileServer(http.FS(staticFiles)).ServeHTTP(w, r)
	})))
	mux.HandleFunc("/api/connections", server.handleConnections)
	mux.HandleFunc("/api/connections/", server.handleConnection)
	mux.HandleFunc("/api/workspaces", server.handleWorkspaces)
	mux.HandleFunc("/api/workspaces/", server.handleWorkspace)
	mux.HandleFunc("/api/test-connection", server.handleTestConnection)
	mux.HandleFunc("/api/run", server.handleRun)
	mux.HandleFunc("/api/history", server.handleHistory)
	mux.HandleFunc("/api/url-checker/", server.handleURLChecker)
	mux.HandleFunc("/api/db-connections", server.handleDBConnections)
	mux.HandleFunc("/api/db-connections/", server.handleDBConnection)
	mux.HandleFunc("/api/auth/login", server.handleLogin)
	mux.HandleFunc("/api/auth/setup-status", server.handleSetupStatus)
	mux.HandleFunc("/api/auth/setup", server.handleInitialSetup)
	mux.HandleFunc("/api/auth/logout", server.handleLogout)
	mux.HandleFunc("/api/auth/me", server.handleCurrentUser)
	mux.HandleFunc("/api/admin/users", server.handleAdminUsers)
	mux.HandleFunc("/api/admin/users/", server.handleAdminUser)
	mux.HandleFunc("/api/admin/factory-reset", server.handleFactoryReset)
	server.handler = localOnly(server.authMiddleware(mux))
	return server, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !isPagePath(r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := s.userFromRequest(r); err != nil {
		if !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, errMissingSession) {
			http.Error(w, "could not validate login session", http.StatusInternalServerError)
			return
		}
		http.ServeFileFS(w, r, webFiles, "web/login.html")
		return
	}
	http.ServeFileFS(w, r, webFiles, "web/index.html")
}

func isPagePath(path string) bool {
	switch path {
	case "/", "/monitoring-ssh", "/url-checker", "/dbeaver-connection", "/manajemen-user":
		return true
	default:
		return false
	}
}

func (s *Server) workspaceID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.Header.Get("X-Workspace-ID"))
	if id == "" {
		id = "default"
	}
	exists, err := s.db.WorkspaceExists(r.Context(), requestUserID(r), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load workspace")
		return "", false
	}
	if !exists {
		writeError(w, http.StatusBadRequest, "workspace does not exist")
		return "", false
	}
	return id, true
}

func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.db.ListWorkspaces(r.Context(), requestUserID(r))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load workspaces")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"workspaces": items})
	case http.MethodPost:
		var request struct {
			Title string `json:"title"`
		}
		if !decodeJSON(w, r, &request) {
			return
		}
		request.Title = strings.TrimSpace(request.Title)
		if request.Title == "" || len([]rune(request.Title)) > 80 {
			writeError(w, http.StatusBadRequest, "workspace title must be between 1 and 80 characters")
			return
		}
		id, err := newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create workspace ID")
			return
		}
		workspace := storage.Workspace{ID: id, Title: request.Title}
		if err := s.db.AddWorkspace(r.Context(), requestUserID(r), workspace); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save workspace")
			return
		}
		writeJSON(w, http.StatusCreated, workspace)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleWorkspace(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/workspaces/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var request struct {
			Title string `json:"title"`
		}
		if !decodeJSON(w, r, &request) {
			return
		}
		request.Title = strings.TrimSpace(request.Title)
		if request.Title == "" || len([]rune(request.Title)) > 80 {
			writeError(w, http.StatusBadRequest, "workspace title must be between 1 and 80 characters")
			return
		}
		updated, err := s.db.RenameWorkspace(r.Context(), requestUserID(r), id, request.Title)
		if err != nil {
			log.Printf("rename workspace: %v", err)
			writeError(w, http.StatusInternalServerError, "could not rename workspace")
			return
		}
		if !updated {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		connections, err := s.db.ListConnections(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load workspace connections")
			return
		}
		deleted, err := s.db.DeleteWorkspace(r.Context(), requestUserID(r), id)
		if err != nil {
			log.Printf("delete workspace: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete workspace")
			return
		}
		if !deleted {
			http.NotFound(w, r)
			return
		}
		s.credentialsMu.Lock()
		for _, connection := range connections {
			delete(s.sessionPasswords, connection.ID)
		}
		s.credentialsMu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		connections, err := s.db.ListConnections(r.Context(), workspaceID)
		if err != nil {
			log.Printf("list connections: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load connections from PostgreSQL")
			return
		}
		s.credentialsMu.RLock()
		items := make([]connectionResponse, 0, len(connections))
		for _, connection := range connections {
			items = append(items, connectionResponse{
				ID: connection.ID, Label: connection.Label, Host: connection.Host,
				Username: connection.Username, Port: connection.Port, Command: connection.Command,
				HasPassword: s.sessionPasswords[connection.ID] != "",
			})
		}
		s.credentialsMu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"connections": items,
		})
	case http.MethodPost:
		var request struct {
			Host     string `json:"host"`
			Username string `json:"username"`
			Password string `json:"password"`
			Port     int    `json:"port"`
			Command  string `json:"command"`
		}
		if !decodeJSON(w, r, &request) {
			return
		}
		if request.Port == 0 {
			request.Port = 22
		}
		connection := sshcheck.Connection{
			Host: strings.TrimSpace(request.Host), Label: strings.TrimSpace(request.Host),
			Username: strings.TrimSpace(request.Username), Port: request.Port,
			Command: strings.TrimSpace(request.Command),
		}
		if err := sshcheck.ValidateConnection(connection); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := sshcheck.ValidatePassword(request.Password); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create connection ID")
			return
		}
		connection.ID = id

		connections, err := s.db.ListConnections(r.Context(), workspaceID)
		if err != nil {
			log.Printf("check connection capacity: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load connections from PostgreSQL")
			return
		}
		if len(connections) >= maxConnections {
			writeError(w, http.StatusConflict, "connection limit reached")
			return
		}
		if err := s.db.AddConnection(r.Context(), workspaceID, connection); err != nil {
			log.Printf("add connection: %v", err)
			writeError(w, http.StatusInternalServerError, "could not save connection to PostgreSQL")
			return
		}
		encryptedPassword, err := s.passwordCipher.encrypt(request.Password)
		if err != nil {
			log.Printf("encrypt SSH password: %v", err)
			_, _ = s.db.DeleteConnection(r.Context(), workspaceID, connection.ID)
			writeError(w, http.StatusInternalServerError, "could not secure SSH password")
			return
		}
		if _, err := s.db.SaveConnectionPassword(r.Context(), connection.ID, encryptedPassword); err != nil {
			log.Printf("save SSH password: %v", err)
			_, _ = s.db.DeleteConnection(r.Context(), workspaceID, connection.ID)
			writeError(w, http.StatusInternalServerError, "could not save SSH password to PostgreSQL")
			return
		}
		s.credentialsMu.Lock()
		s.sessionPasswords[connection.ID] = request.Password
		s.credentialsMu.Unlock()
		writeJSON(w, http.StatusCreated, connectionResponse{
			ID: connection.ID, Label: connection.Label, Host: connection.Host,
			Username: connection.Username, Port: connection.Port, Command: connection.Command,
			HasPassword: true,
		})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleConnection(w http.ResponseWriter, r *http.Request) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/connections/")
	parts := strings.Split(path, "/")
	if len(parts) == 2 && parts[1] == "credentials" {
		s.handleCredentials(w, r, parts[0])
		return
	}
	if len(parts) == 2 && parts[1] == "command" {
		s.handleCommand(w, r, parts[0])
		return
	}
	if len(parts) != 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPut {
		s.handleUpdateConnection(w, r, workspaceID, parts[0])
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	id := parts[0]

	deleted, err := s.db.DeleteConnection(r.Context(), workspaceID, id)
	if err != nil {
		log.Printf("delete connection: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete connection from PostgreSQL")
		return
	}
	if !deleted {
		http.NotFound(w, r)
		return
	}
	s.credentialsMu.Lock()
	delete(s.sessionPasswords, id)
	s.credentialsMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request, workspaceID, id string) {
	var request struct {
		Host     string `json:"host"`
		Username string `json:"username"`
		Password string `json:"password"`
		Port     int    `json:"port"`
		Command  string `json:"command"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Port == 0 {
		request.Port = 22
	}
	connection := sshcheck.Connection{
		ID:       id,
		Host:     strings.TrimSpace(request.Host),
		Label:    strings.TrimSpace(request.Host),
		Username: strings.TrimSpace(request.Username),
		Port:     request.Port,
		Command:  strings.TrimSpace(request.Command),
	}
	if err := sshcheck.ValidateConnection(connection); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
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
			writeError(w, http.StatusInternalServerError, "could not secure SSH password")
			return
		}
	} else {
		s.credentialsMu.RLock()
		hasPassword := s.sessionPasswords[id] != ""
		s.credentialsMu.RUnlock()
		if !hasPassword {
			writeError(w, http.StatusBadRequest, "SSH password is required for this connection")
			return
		}
	}
	updated, err := s.db.UpdateConnection(r.Context(), workspaceID, connection, encryptedPassword, updatePassword)
	if err != nil {
		log.Printf("update connection: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update connection")
		return
	}
	if !updated {
		http.NotFound(w, r)
		return
	}
	if updatePassword {
		s.credentialsMu.Lock()
		s.sessionPasswords[id] = request.Password
		s.credentialsMu.Unlock()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request struct {
		Host     string `json:"host"`
		Username string `json:"username"`
		Password string `json:"password"`
		Port     int    `json:"port"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Port == 0 {
		request.Port = 22
	}
	connection := sshcheck.Connection{
		Host: strings.TrimSpace(request.Host), Label: strings.TrimSpace(request.Host),
		Username: strings.TrimSpace(request.Username), Port: request.Port,
	}
	if err := sshcheck.ValidateConnection(connection); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := sshcheck.ValidatePassword(request.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result := sshcheck.Run(r.Context(), connection, "true", request.Password)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request, id string) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPut {
		methodNotAllowed(w)
		return
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}
	var request struct {
		Command string `json:"command"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Command = strings.TrimSpace(request.Command)
	if err := sshcheck.ValidateCheck(request.Command); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.db.UpdateConnectionCommand(r.Context(), workspaceID, id, request.Command)
	if err != nil {
		log.Printf("update connection command: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save command to PostgreSQL")
		return
	}
	if !updated {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCredentials(w http.ResponseWriter, r *http.Request, id string) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		connections, err := s.db.ListConnections(r.Context(), workspaceID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load connections from PostgreSQL")
			return
		}
		found := false
		for _, connection := range connections {
			if connection.ID == id {
				found = true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		s.credentialsMu.RLock()
		password := s.sessionPasswords[id]
		s.credentialsMu.RUnlock()
		if password == "" {
			writeError(w, http.StatusNotFound, "no saved SSH password for this connection")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"password": password})
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := sshcheck.ValidatePassword(request.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	connections, err := s.db.ListConnections(r.Context(), workspaceID)
	if err != nil {
		log.Printf("load connection for password update: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load connections from PostgreSQL")
		return
	}
	found := false
	for _, connection := range connections {
		if connection.ID == id {
			found = true
			break
		}
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	encryptedPassword, err := s.passwordCipher.encrypt(request.Password)
	if err != nil {
		log.Printf("encrypt SSH password: %v", err)
		writeError(w, http.StatusInternalServerError, "could not secure SSH password")
		return
	}
	if _, err := s.db.SaveConnectionPassword(r.Context(), id, encryptedPassword); err != nil {
		log.Printf("save SSH password: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save SSH password to PostgreSQL")
		return
	}
	s.credentialsMu.Lock()
	s.sessionPasswords[id] = request.Password
	s.credentialsMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request struct {
		IDs []string `json:"ids"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.IDs) == 0 || len(request.IDs) > maxConnections {
		writeError(w, http.StatusBadRequest, "select between 1 and 100 connections")
		return
	}

	connections, err := s.db.ListConnections(r.Context(), workspaceID)
	if err != nil {
		log.Printf("load connections for SSH run: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load connections from PostgreSQL")
		return
	}
	byID := make(map[string]sshcheck.Connection, len(connections))
	for _, connection := range connections {
		byID[connection.ID] = connection
	}
	s.credentialsMu.RLock()
	passwords := make(map[string]string, len(s.sessionPasswords))
	for id, password := range s.sessionPasswords {
		passwords[id] = password
	}
	s.credentialsMu.RUnlock()
	selected := make([]sshcheck.Connection, 0, len(request.IDs))
	seen := make(map[string]bool, len(request.IDs))
	for _, id := range request.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		connection, ok := byID[id]
		if !ok {
			writeError(w, http.StatusBadRequest, "one or more selected connections no longer exist")
			return
		}
		selected = append(selected, connection)
	}

	runAt := time.Now().UTC()
	results := make([]sshcheck.Result, len(selected))
	var workers sync.WaitGroup
	limit := make(chan struct{}, 5)
	for i, connection := range selected {
		workers.Add(1)
		go func(index int, connection sshcheck.Connection) {
			defer workers.Done()
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			case <-r.Context().Done():
				results[index] = sshcheck.Result{
					ID: connection.ID, Label: connection.Label, Check: connection.Command, CheckedAt: time.Now().UTC(),
					Error: "request cancelled",
				}
				return
			}
			password := passwords[connection.ID]
			if password == "" {
				results[index] = sshcheck.Result{
					ID: connection.ID, Label: connection.Label, Check: connection.Command, CheckedAt: time.Now().UTC(),
					Error: "SSH password must be entered for this session",
				}
				return
			}
			results[index] = sshcheck.Run(r.Context(), connection, connection.Command, password)
		}(i, connection)
	}
	workers.Wait()
	runID, err := newID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create run ID")
		return
	}
	history := make([]storage.HistoryEntry, len(results))
	for i, result := range results {
		history[i] = storage.HistoryEntry{
			WorkspaceID: workspaceID,
			RunID:       runID, ConnectionID: selected[i].ID, Label: selected[i].Label,
			Host: selected[i].Host, Check: result.Check, Output: result.Output,
			Error: result.Error, Success: result.Success, Truncated: result.Truncated,
			DurationMS: result.DurationMS,
		}
	}
	if err := s.db.SaveHistory(r.Context(), history); err != nil {
		log.Printf("save SSH run history: %v", err)
		writeError(w, http.StatusInternalServerError, "SSH checks ran, but their results could not be saved to PostgreSQL")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"runId": runID, "runAt": runAt, "results": results})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	workspaceID, ok := s.workspaceID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		period := r.URL.Query().Get("period")
		deleted, err := s.db.DeleteHistory(r.Context(), workspaceID, period)
		if err != nil {
			if period != "hour" && period != "today" && period != "3days" && period != "7days" && period != "all" {
				writeError(w, http.StatusBadRequest, "period must be hour, today, 3days, 7days, or all")
				return
			}
			log.Printf("delete check history: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete check history from PostgreSQL")
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	limit := 15
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be an integer")
			return
		}
		limit = parsed
	}
	if limit < 1 || limit > 100 {
		writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
		return
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "page must be a positive integer")
			return
		}
		page = parsed
	}
	total, err := s.db.CountHistory(r.Context(), workspaceID)
	if err != nil {
		log.Printf("count check history: %v", err)
		writeError(w, http.StatusInternalServerError, "could not count history from PostgreSQL")
		return
	}
	lastPage := (total + limit - 1) / limit
	if lastPage < 1 {
		lastPage = 1
	}
	if page > lastPage {
		page = lastPage
	}
	entries, err := s.db.ListHistory(r.Context(), workspaceID, limit, (page-1)*limit)
	if err != nil {
		log.Printf("list check history: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load history from PostgreSQL")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"history": entries, "total": total, "page": page, "pageSize": limit})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON value")
		return false
	}
	return true
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && host != "127.0.0.1" {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			parsedOrigin, err := url.Parse(origin)
			if err != nil || parsedOrigin.Scheme != "http" || !strings.EqualFold(parsedOrigin.Host, r.Host) {
				http.Error(w, "same-origin requests only", http.StatusForbidden)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func newID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

