package app

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"sshmonitor/internal/storage"
	"sshmonitor/internal/urlcheck"
)

const maxURLsPerRun = 100
const urlHistoryPageSize = 15

func (s *Server) handleURLChecker(w http.ResponseWriter, r *http.Request) {
	switch strings.TrimPrefix(r.URL.Path, "/api/url-checker/") {
	case "urls":
		s.handleSavedURLs(w, r)
	case "run":
		s.handleURLCheckRun(w, r)
	case "history":
		s.handleURLHistory(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleURLHistory(w http.ResponseWriter, r *http.Request) {
	userID := requestUserID(r)
	if r.Method == http.MethodDelete {
		period := r.URL.Query().Get("period")
		switch period {
		case "hour", "today", "3days", "7days", "all":
		default:
			writeError(w, http.StatusBadRequest, "invalid URL history deletion period")
			return
		}
		deleted, err := s.db.DeleteURLHistory(r.Context(), userID, period)
		if err != nil {
			log.Printf("delete URL check history: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete URL check history")
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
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
	total, err := s.db.CountURLHistory(r.Context(), userID)
	if err != nil {
		log.Printf("count URL check history: %v", err)
		writeError(w, http.StatusInternalServerError, "could not count URL check history")
		return
	}
	lastPage := (total + urlHistoryPageSize - 1) / urlHistoryPageSize
	if lastPage < 1 {
		lastPage = 1
	}
	if page > lastPage {
		page = lastPage
	}
	entries, err := s.db.ListURLHistory(r.Context(), userID, urlHistoryPageSize, (page-1)*urlHistoryPageSize)
	if err != nil {
		log.Printf("list URL check history: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load URL check history")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"history": entries, "total": total, "page": page, "pageSize": urlHistoryPageSize,
	})
}

func (s *Server) handleSavedURLs(w http.ResponseWriter, r *http.Request) {
	userID := requestUserID(r)
	switch r.Method {
	case http.MethodGet:
		urls, err := s.db.ListURLs(r.Context(), userID)
		if err != nil {
			log.Printf("list saved URLs: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load saved URLs")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"urls": urls})
	case http.MethodPut:
		var request struct {
			URLs []string `json:"urls"`
		}
		if !decodeJSON(w, r, &request) {
			return
		}
		urls, err := normalizeURLs(request.URLs)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.db.ReplaceURLs(r.Context(), userID, urls); err != nil {
			log.Printf("save URL list: %v", err)
			writeError(w, http.StatusInternalServerError, "could not save URL list")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"urls": urls})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleURLCheckRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var request struct {
		URLs []string `json:"urls"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	urls, err := normalizeURLs(request.URLs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "masukkan minimal satu URL")
		return
	}

	runAt := time.Now().UTC()
	results := make([]urlcheck.Result, len(urls))
	semaphore := make(chan struct{}, 10)
	var workers sync.WaitGroup
	for index, target := range urls {
		workers.Add(1)
		go func(index int, target string) {
			defer workers.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-r.Context().Done():
				results[index] = urlcheck.Result{
					URL: target, Error: "pemeriksaan dibatalkan", CheckedAt: time.Now().UTC(),
				}
				return
			}
			results[index] = urlcheck.Check(r.Context(), target)
		}(index, target)
	}
	workers.Wait()

	history := make([]storage.URLCheckHistory, len(results))
	for index, result := range results {
		history[index] = storage.URLCheckHistory{
			URL: result.URL, StatusCode: result.StatusCode, Success: result.Success,
			DurationMS: result.DurationMS, Error: result.Error, CheckedAt: result.CheckedAt,
		}
	}
	if err := s.db.SaveURLHistory(r.Context(), requestUserID(r), history); err != nil {
		log.Printf("save URL check history: %v", err)
		writeError(w, http.StatusInternalServerError, "checks finished but history could not be saved")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"runAt": runAt, "results": results,
	})
}

func normalizeURLs(values []string) ([]string, error) {
	if len(values) > maxURLsPerRun {
		return nil, fmt.Errorf("maksimal %d URL per sekali proses", maxURLsPerRun)
	}
	urls := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		target := strings.TrimSpace(value)
		if target == "" {
			continue
		}
		if err := urlcheck.ValidateURL(target); err != nil {
			return nil, fmt.Errorf("%s: %w", target, err)
		}
		parsed, _ := url.Parse(target)
		parsed.Scheme = strings.ToLower(parsed.Scheme)
		target = parsed.String()
		if _, exists := seen[target]; exists {
			continue
		}
		seen[target] = struct{}{}
		urls = append(urls, target)
	}
	return urls, nil
}

