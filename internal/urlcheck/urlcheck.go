package urlcheck

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const requestTimeout = 10 * time.Second

var httpClient = &http.Client{
	Timeout: requestTimeout,
	CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("terlalu banyak pengalihan URL")
		}
		return nil
	},
}

// ValidateURL accepts only absolute HTTP and HTTPS URLs.
func ValidateURL(value string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" || (!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) {
		return errors.New("URL harus berupa alamat HTTP atau HTTPS yang valid")
	}
	if len(value) > 2048 {
		return errors.New("URL maksimal 2048 karakter")
	}
	return nil
}

type Result struct {
	URL        string    `json:"url"`
	StatusCode int       `json:"statusCode"`
	Success    bool      `json:"success"`
	DurationMS int64     `json:"durationMs"`
	Error      string    `json:"error,omitempty"`
	CheckedAt  time.Time `json:"checkedAt"`
}

func Check(ctx context.Context, target string) Result {
	started := time.Now()
	result := Result{URL: target, CheckedAt: started.UTC()}
	if err := ValidateURL(target); err != nil {
		result.Error = err.Error()
		return result
	}

	requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target, nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	request.Header.Set("User-Agent", "SSHMonitor-URLChecker/1.0")

	response, err := httpClient.Do(request)
	result.DurationMS = time.Since(started).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	result.StatusCode = response.StatusCode
	result.Success = response.StatusCode < http.StatusBadRequest
	if !result.Success {
		result.Error = response.Status
	}
	result.DurationMS = time.Since(started).Milliseconds()
	return result
}
