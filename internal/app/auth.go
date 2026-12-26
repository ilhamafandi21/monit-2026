package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"sshmonitor/internal/storage"
)

const (
	sessionCookieName = "sshmonitor_session"
	sessionLifetime   = 12 * time.Hour
	passwordRounds    = 310000
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,64}$`)

var moduleNames = map[string]string{
	"monitoring-ssh":     "Monitoring SSH",
	"url-checker":        "URL Checker",
	"dbeaver-connection": "DBeaver Connection",
}

type authContextKey struct{}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userRequest struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	IsAdmin  bool     `json:"isAdmin"`
	Modules  []string `json:"modules"`
}

func EnsureInitialAdmin(ctx context.Context, db *storage.Store, username, password string) (bool, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		username = "admin"
	}
	if !usernamePattern.MatchString(username) {
		return false, errors.New("initial administrator username must be 3-64 letters, numbers, dots, underscores, or hyphens")
	}
	if password == "" || utf8.RuneCountInString(password) > 5 {
		return false, errors.New("initial administrator password must be between 1 and 5 characters")
	}
	id, err := newID()
	if err != nil {
		return false, err
	}
	salt, hash, err := hashPassword(password)
	if err != nil {
		return false, err
	}
	return db.BootstrapAdministrator(ctx, id, username, salt, hash)
}

func hashPassword(password string) ([]byte, []byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, fmt.Errorf("generate password salt: %w", err)
	}
	return salt, pbkdf2SHA256([]byte(password), salt, passwordRounds, 32), nil
}

func pbkdf2SHA256(password, salt []byte, iterations, length int) []byte {
	result := make([]byte, 0, length)
	for block := uint32(1); len(result) < length; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		value := append([]byte(nil), u...)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range value {
				value[j] ^= u[j]
			}
		}
		result = append(result, value...)
	}
	return result[:length]
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/setup-status" || r.URL.Path == "/api/auth/setup" {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.userFromRequest(r)
		if errors.Is(err, sql.ErrNoRows) || err == errMissingSession {
			writeError(w, http.StatusUnauthorized, "silakan login terlebih dahulu")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not validate login session")
			return
		}
		ctx := context.WithValue(r.Context(), authContextKey{}, user)
		r = r.WithContext(ctx)
		if strings.HasPrefix(r.URL.Path, "/api/admin/") && !user.IsAdmin {
			writeError(w, http.StatusForbidden, "akses administrator diperlukan")
			return
		}
		if module := moduleForAPI(r.URL.Path); module != "" && !user.IsAdmin && !hasModule(user, module) {
			writeError(w, http.StatusForbidden, "akses ke modul ini tidak diberikan")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	hasUsers, err := s.db.HasUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check initial setup")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needsSetup": !hasUsers})
}

func (s *Server) handleInitialSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request userRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Username = strings.TrimSpace(request.Username)
	if !usernamePattern.MatchString(request.Username) {
		writeError(w, http.StatusBadRequest, "username harus 3-64 karakter: huruf, angka, titik, garis bawah, atau tanda hubung")
		return
	}
	if request.Password == "" || len([]rune(request.Password)) > 5 {
		writeError(w, http.StatusBadRequest, "password wajib diisi dan maksimal 5 karakter")
		return
	}
	salt, hash, err := hashPassword(request.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not secure password")
		return
	}
	id, err := newID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create user ID")
		return
	}
	created, err := s.db.BootstrapAdministrator(r.Context(), id, request.Username, salt, hash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create initial administrator")
		return
	}
	if !created {
		writeError(w, http.StatusConflict, "setup awal sudah selesai. Silakan masuk dengan akun yang tersedia")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

var errMissingSession = errors.New("missing session")

func moduleForAPI(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/connections"), strings.HasPrefix(path, "/api/workspaces"), strings.HasPrefix(path, "/api/test-connection"), strings.HasPrefix(path, "/api/run"), strings.HasPrefix(path, "/api/history"):
		return "monitoring-ssh"
	case strings.HasPrefix(path, "/api/url-checker/"):
		return "url-checker"
	case strings.HasPrefix(path, "/api/db-connections"):
		return "dbeaver-connection"
	default:
		return ""
	}
}

func hasModule(user storage.User, module string) bool {
	for _, granted := range user.Modules {
		if granted == module {
			return true
		}
	}
	return false
}

func requestUser(r *http.Request) storage.User {
	user, _ := r.Context().Value(authContextKey{}).(storage.User)
	return user
}

func requestUserID(r *http.Request) string {
	return requestUser(r).ID
}

func (s *Server) userFromRequest(r *http.Request) (storage.User, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return storage.User{}, errMissingSession
	}
	token, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || len(token) != 32 {
		return storage.User{}, errMissingSession
	}
	hash := sha256.Sum256(token)
	return s.db.UserBySession(r.Context(), hash[:])
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request loginRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.Username) > 64 || len(request.Password) > 1024 {
		writeError(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	user, err := s.db.FindUserByUsername(r.Context(), strings.TrimSpace(request.Username))
	if errors.Is(err, sql.ErrNoRows) {
		fakeSalt := []byte("login-failure-padding")
		_ = pbkdf2SHA256([]byte(request.Password), fakeSalt, passwordRounds, 32)
		writeError(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify user")
		return
	}
	computed := pbkdf2SHA256([]byte(request.Password), user.Salt, passwordRounds, len(user.Hash))
	if subtle.ConstantTimeCompare(computed, user.Hash) != 1 {
		writeError(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create login session")
		return
	}
	expires := time.Now().Add(sessionLifetime)
	hash := sha256.Sum256(token)
	if err := s.db.CreateSession(r.Context(), user.ID, hash[:], expires); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save login session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: base64.RawURLEncoding.EncodeToString(token), Path: "/",
		Expires: expires, MaxAge: int(sessionLifetime.Seconds()), HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if token, err := base64.RawURLEncoding.DecodeString(cookie.Value); err == nil {
			hash := sha256.Sum256(token)
			_ = s.db.DeleteSession(r.Context(), hash[:])
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCurrentUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	user := requestUser(r)
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		users, err := s.db.ListUsers(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load users")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"users": users, "modules": moduleNames})
	case http.MethodPost:
		var request userRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		if err := validateUserRequest(request, true); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		salt, hash, err := hashPassword(request.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not secure password")
			return
		}
		id, err := newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create user ID")
			return
		}
		workspaceID, err := newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create user workspace")
			return
		}
		user := storage.User{ID: id, Username: strings.TrimSpace(request.Username), IsAdmin: request.IsAdmin, Modules: normalizeModules(request.Modules)}
		if err := s.db.CreateUser(r.Context(), requestUserID(r), user, workspaceID, salt, hash); err != nil {
			writeError(w, http.StatusConflict, "username sudah digunakan atau user tidak bisa disimpan")
			return
		}
		writeJSON(w, http.StatusCreated, user)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleFactoryReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request struct {
		Confirmation string `json:"confirmation"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Confirmation != "RESET" {
		writeError(w, http.StatusBadRequest, "konfirmasi reset tidak cocok")
		return
	}
	if err := s.db.FactoryReset(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "reset pabrik gagal")
		return
	}
	s.credentialsMu.Lock()
	s.sessionPasswords = make(map[string]string)
	s.dbPasswords = make(map[string]string)
	s.credentialsMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminUser(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var request userRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		if err := validateUserRequest(request, false); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !request.IsAdmin {
			users, err := s.db.ListUsers(r.Context())
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not load users")
				return
			}
			isTargetAdmin := false
			otherAdmins := 0
			for _, existing := range users {
				if existing.IsAdmin {
					if existing.ID == id {
						isTargetAdmin = true
					} else {
						otherAdmins++
					}
				}
			}
			if isTargetAdmin && otherAdmins == 0 {
				writeError(w, http.StatusConflict, "minimal harus ada satu administrator")
				return
			}
		}
		user := storage.User{ID: id, Username: strings.TrimSpace(request.Username), IsAdmin: request.IsAdmin, Modules: normalizeModules(request.Modules)}
		var salt, hash []byte
		if request.Password != "" {
			var err error
			salt, hash, err = hashPassword(request.Password)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not secure password")
				return
			}
		}
		updated, err := s.db.UpdateUser(r.Context(), user, salt, hash, request.Password != "")
		if err != nil {
			writeError(w, http.StatusConflict, "username sudah digunakan atau user tidak bisa diperbarui")
			return
		}
		if !updated {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, user)
	case http.MethodDelete:
		current, _ := r.Context().Value(authContextKey{}).(storage.User)
		if current.ID == id {
			writeError(w, http.StatusBadRequest, "akun yang sedang digunakan tidak dapat dihapus")
			return
		}
		users, err := s.db.ListUsers(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load users")
			return
		}
		admins := 0
		for _, user := range users {
			if user.IsAdmin {
				admins++
			}
		}
		for _, user := range users {
			if user.ID == id && user.IsAdmin && admins <= 1 {
				writeError(w, http.StatusConflict, "minimal harus ada satu administrator")
				return
			}
		}
		sshIDs, dbIDs, err := s.db.OwnedCredentialIDs(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load user credentials")
			return
		}
		deleted, err := s.db.DeleteUser(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not delete user")
			return
		}
		if !deleted {
			http.NotFound(w, r)
			return
		}
		s.credentialsMu.Lock()
		for _, credentialID := range sshIDs {
			delete(s.sessionPasswords, credentialID)
		}
		for _, credentialID := range dbIDs {
			delete(s.dbPasswords, credentialID)
		}
		s.credentialsMu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func validateUserRequest(request userRequest, requirePassword bool) error {
	request.Username = strings.TrimSpace(request.Username)
	if !usernamePattern.MatchString(request.Username) {
		return errors.New("username harus 3-64 karakter: huruf, angka, titik, garis bawah, atau tanda hubung")
	}
	if requirePassword && request.Password == "" {
		return errors.New("password wajib diisi")
	}
	if len([]rune(request.Password)) > 5 {
		return errors.New("password maksimal 5 karakter")
	}
	for _, module := range request.Modules {
		if _, ok := moduleNames[module]; !ok {
			return errors.New("grant modul tidak valid")
		}
	}
	return nil
}

func normalizeModules(modules []string) []string {
	seen := make(map[string]bool, len(modules))
	result := make([]string, 0, len(modules))
	for _, module := range modules {
		if _, ok := moduleNames[module]; ok && !seen[module] {
			seen[module] = true
			result = append(result, module)
		}
	}
	return result
}
