
package sshcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxOutputBytes = 16 * 1024
	maxCommandBytes = 4096
	commandTimeout = 15 * time.Second
)

var (
	// Username SSH tetap menggunakan karakter yang aman.
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

type Connection struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Host     string `json:"host"`
	Username string `json:"username"`
	Port     int    `json:"port"`
	Command  string `json:"command"`
}

type Result struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Check      string `json:"check"`
	CheckedAt  time.Time `json:"checkedAt"`
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
	Success    bool   `json:"success"`
	Truncated  bool   `json:"truncated,omitempty"`
	DurationMS int64  `json:"durationMs"`
}

func ValidateConnection(connection Connection) error {
	if strings.TrimSpace(connection.Label) == "" || len(connection.Label) > 60 {
		return errors.New("label must be between 1 and 60 characters")
	}

	ip := net.ParseIP(connection.Host)
	if ip == nil || ip.To4() == nil || strings.Contains(connection.Host, ":") {
		return errors.New("host must be a valid IPv4 address")
	}

	if !usernamePattern.MatchString(connection.Username) {
		return errors.New("invalid SSH username")
	}

	if connection.Port < 1 || connection.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}

	// Command bersifat opsional pada validasi koneksi.
	// Jika tersedia, validasi formatnya tanpa whitelist.
	if connection.Command != "" {
		if err := ValidateCheck(connection.Command); err != nil {
			return err
		}
	}

	return nil
}

// Tidak ada lagi daftar command statis.
// Command dapat dikirim secara dinamis.
func CheckNames() []string {
	return []string{}
}

// Menerima semua jenis command dan simbol.
// Hanya menolak command kosong, terlalu panjang, atau mengandung NUL.
func ValidateCheck(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("command cannot be empty")
	}

	if len(command) > maxCommandBytes {
		return fmt.Errorf("command exceeds maximum length of %d bytes", maxCommandBytes)
	}

	if strings.ContainsRune(command, '\x00') {
		return errors.New("command contains invalid null character")
	}

	return nil
}

func Run(
	ctx context.Context,
	connection Connection,
	check string,
	password string,
) Result {
	result := Result{
		ID: connection.ID,
		Label: connection.Label,
		Check: check,
		CheckedAt: time.Now().UTC(),
	}

	// Validasi command bebas.
	if err := ValidateCheck(check); err != nil {
		result.Error = err.Error()
		return result
	}

	// Validasi koneksi SSH.
	if err := ValidateConnection(connection); err != nil {
		result.Error = err.Error()
		return result
	}

	// Validasi password.
	if err := ValidatePassword(password); err != nil {
		result.Error = err.Error()
		return result
	}

	// Timeout eksekusi.
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	args := []string{
		"-o", "StrictHostKeyChecking=yes",
		"-o", "ConnectTimeout=8",
		"-o", "NumberOfPasswordPrompts=1",
		"-o", "PreferredAuthentications=password,keyboard-interactive",
		"-o", "PubkeyAuthentication=no",
		"-p", strconv.Itoa(connection.Port),
		connection.Username + "@" + connection.Host,

		// Kirim command secara langsung tanpa whitelist.
		check,
	}

	stdout := &limitedBuffer{}
	stderr := &limitedBuffer{}

	started := time.Now()
	result.CheckedAt = started.UTC()

	cmdArgs := append([]string{"-e", "ssh"}, args...)

	cmd := exec.CommandContext(ctx, "sshpass", cmdArgs...)

	cmd.Env = withPassword(os.Environ(), password)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()

	result.DurationMS = time.Since(started).Milliseconds()
	result.Output = strings.TrimSpace(stdout.String())
	result.Truncated = stdout.truncated || stderr.truncated

	if err != nil {
		message := strings.TrimSpace(stderr.String())

		if ctx.Err() != nil {
			message = "SSH command timed out or was cancelled"
		} else if message == "" {
			message = err.Error()
		}

		result.Error = message
		return result
	}

	result.Success = true
	return result
}

type limitedBuffer struct {
	buffer    bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(value []byte) (int, error) {
	originalLength := len(value)

	remaining := maxOutputBytes - b.buffer.Len()

	if remaining <= 0 {
		b.truncated = true
		return originalLength, nil
	}

	if len(value) > remaining {
		value = value[:remaining]
		b.truncated = true
	}

	_, err := b.buffer.Write(value)

	return originalLength, err
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

func ValidatePassword(password string) error {
	if password == "" || len(password) > 1024 ||
		strings.ContainsRune(password, '\x00') {
		return errors.New("password must be between 1 and 1024 bytes")
	}

	return nil
}

func withPassword(environment []string, password string) []string {
	result := make([]string, 0, len(environment)+1)

	for _, entry := range environment {
		if !strings.HasPrefix(entry, "SSHPASS=") {
			result = append(result, entry)
		}
	}

	return append(result, "SSHPASS="+password)
}

func IsSSHAvailable() error {
	for _, binary := range []string{"ssh", "sshpass"} {
		if _, err := exec.LookPath(binary); err != nil {
			return fmt.Errorf("%s not found in PATH: %w", binary, err)
		}
	}

	return nil
}
