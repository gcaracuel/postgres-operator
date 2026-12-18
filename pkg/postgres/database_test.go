package postgres

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lib/pq"
)

func TestDefaultPrivilegesSQL(t *testing.T) {
	tests := []struct {
		name     string
		format   string
		args     []interface{}
		expected string
	}{
		{
			name:   "DEFAULT_PRIVS_SCHEMA includes FOR ROLE",
			format: DEFAULT_PRIVS_SCHEMA,
			args:   []interface{}{"owner-role", "public", "SELECT", "reader-role"},
			expected: `ALTER DEFAULT PRIVILEGES FOR ROLE "owner-role" IN SCHEMA "public" GRANT SELECT ON TABLES TO "reader-role"`,
		},
		{
			name:   "DEFAULT_PRIVS_SCHEMA with writer privs",
			format: DEFAULT_PRIVS_SCHEMA,
			args:   []interface{}{"owner-role", "public", "SELECT,INSERT,DELETE,UPDATE", "writer-role"},
			expected: `ALTER DEFAULT PRIVILEGES FOR ROLE "owner-role" IN SCHEMA "public" GRANT SELECT,INSERT,DELETE,UPDATE ON TABLES TO "writer-role"`,
		},
		{
			name:   "DEFAULT_PRIVS_SCHEMA with writer as creator",
			format: DEFAULT_PRIVS_SCHEMA,
			args:   []interface{}{"writer-role", "public", "SELECT", "reader-role"},
			expected: `ALTER DEFAULT PRIVILEGES FOR ROLE "writer-role" IN SCHEMA "public" GRANT SELECT ON TABLES TO "reader-role"`,
		},
		{
			name:   "DEFAULT_PRIVS_FUNCTIONS includes FOR ROLE",
			format: DEFAULT_PRIVS_FUNCTIONS,
			args:   []interface{}{"owner-role", "public", "EXECUTE", "writer-role"},
			expected: `ALTER DEFAULT PRIVILEGES FOR ROLE "owner-role" IN SCHEMA "public" GRANT EXECUTE ON FUNCTIONS TO "writer-role"`,
		},
		{
			name:   "DEFAULT_PRIVS_SEQUENCES includes FOR ROLE",
			format: DEFAULT_PRIVS_SEQUENCES,
			args:   []interface{}{"owner-role", "public", "USAGE,SELECT", "writer-role"},
			expected: `ALTER DEFAULT PRIVILEGES FOR ROLE "owner-role" IN SCHEMA "public" GRANT USAGE,SELECT ON SEQUENCES TO "writer-role"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fmt.Sprintf(tt.format, tt.args...)
			if got != tt.expected {
				t.Errorf("got:  %s\nwant: %s", got, tt.expected)
			}
		})
	}
}

func TestDefaultPrivilegesConstantsContainForRole(t *testing.T) {
	constants := map[string]string{
		"DEFAULT_PRIVS_SCHEMA":    DEFAULT_PRIVS_SCHEMA,
		"DEFAULT_PRIVS_FUNCTIONS": DEFAULT_PRIVS_FUNCTIONS,
		"DEFAULT_PRIVS_SEQUENCES": DEFAULT_PRIVS_SEQUENCES,
	}

	for name, format := range constants {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(format, "FOR ROLE") {
				t.Errorf("%s is missing FOR ROLE clause: %s", name, format)
			}
		})
	}
}

func TestGrantConnectSQL(t *testing.T) {
	got := fmt.Sprintf(GRANT_CONNECT, "my-db", "my-db-reader")
	want := `GRANT CONNECT ON DATABASE "my-db" TO "my-db-reader"`
	if got != want {
		t.Errorf("got:  %s\nwant: %s", got, want)
	}
}

func TestGrantConnectSkipsEmptyArguments(t *testing.T) {
	// No database connection is needed: the statement is not even attempted.
	c := &pg{}
	for _, args := range [][2]string{{"", "my-db-reader"}, {"my-db", ""}} {
		if err := c.GrantConnect(args[0], args[1]); err != nil {
			t.Errorf("GrantConnect(%q, %q): unexpected error: %v", args[0], args[1], err)
		}
	}
}

func TestConnectErrorClassifiesMissingObjectsAsNotReady(t *testing.T) {
	for _, code := range []pq.ErrorCode{"3D000", "42704"} {
		t.Run(string(code), func(t *testing.T) {
			err := connectError(&pq.Error{Code: code, Message: "does not exist"})
			if !IsNotReady(err) {
				t.Errorf("expected a not-ready error, got: %v", err)
			}
			// The original message must survive so the log line is useful.
			if !strings.Contains(err.Error(), "does not exist") {
				t.Errorf("expected the postgres message to be kept, got: %v", err)
			}
		})
	}
}

func TestConnectErrorHintsOnInsufficientPrivilege(t *testing.T) {
	err := connectError(&pq.Error{Code: "42501", Message: "permission denied for database"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if IsNotReady(err) {
		t.Errorf("insufficient privilege must not be reported as not ready: %v", err)
	}
	if !strings.Contains(err.Error(), "grant option") {
		t.Errorf("expected a hint about the privilege the operator role needs, got: %v", err)
	}
}

func TestConnectErrorPassesThroughOtherErrors(t *testing.T) {
	pgErr := &pq.Error{Code: "42P01", Message: "undefined_table"}
	if got := connectError(pgErr); got != pgErr {
		t.Errorf("expected the original error, got: %v", got)
	}

	plain := errors.New("connection reset by peer")
	if got := connectError(plain); got != plain {
		t.Errorf("expected the original error, got: %v", got)
	}
}
