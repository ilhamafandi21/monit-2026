package sshcheck

import (
	"strings"
	"testing"
)

func TestValidateConnection(t *testing.T) {
	for _, command := range []string{"hostname", "uptime", "whoami", "df -h", "df -h /", "id", "ps aux | grep ssh"} {
		valid := Connection{Label: "production", Host: "192.0.2.10", Username: "deploy", Port: 22, Command: command}
		if err := ValidateConnection(valid); err != nil {
			t.Errorf("valid command %q rejected: %v", command, err)
		}
	}

	tests := []struct {
		name       string
		connection Connection
	}{
		{"hostname instead of IPv4", Connection{Label: "host", Host: "example.com", Port: 22}},
		{"shell metacharacter in host", Connection{Label: "host", Host: "192.0.2.1;id", Username: "deploy", Port: 22, Command: "hostname"}},
		{"option-like host", Connection{Label: "host", Host: "-oProxyCommand=bad", Username: "deploy", Port: 22, Command: "hostname"}},
		{"invalid username", Connection{Label: "host", Host: "192.0.2.10", Username: "deploy;id", Port: 22, Command: "hostname"}},
		{"invalid port", Connection{Label: "host", Host: "192.0.2.10", Username: "deploy", Port: 65536, Command: "hostname"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateConnection(test.connection); err == nil {
				t.Fatal("expected invalid connection to be rejected")
			}
		})
	}
}

func TestValidateCheckAllowsArbitraryCommands(t *testing.T) {
	for _, command := range []string{"id", "ps aux | grep ssh", "printf '%s\\n' hello"} {
		if err := ValidateCheck(command); err != nil {
			t.Errorf("arbitrary command %q rejected: %v", command, err)
		}
	}
}

func TestValidateCheckRejectsInvalidCommands(t *testing.T) {
	for _, command := range []string{"", "   ", strings.Repeat("x", maxCommandBytes+1), "bad\x00command"} {
		if err := ValidateCheck(command); err == nil {
			t.Errorf("invalid command %q accepted", command)
		}
	}
}

func TestCheckNamesAreEmptyForArbitraryCommands(t *testing.T) {
	if names := CheckNames(); len(names) != 0 {
		t.Fatalf("expected no fixed command list, got %#v", names)
	}
}
func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("session-only-password"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
	for _, password := range []string{"", "bad\x00password", strings.Repeat("x", 1025)} {
		if err := ValidatePassword(password); err == nil {
			t.Fatal("expected invalid password to be rejected")
		}
	}
}
