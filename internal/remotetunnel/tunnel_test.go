package remotetunnel

import "testing"

func TestParseRemoteURL(t *testing.T) {
	cfg, err := ParseRemoteURL("ssh://arturgudiev@158.160.36.7")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.SSHUser != "arturgudiev" {
		t.Fatalf("SSHUser = %q, want arturgudiev", cfg.SSHUser)
	}
	if cfg.SSHHost != "158.160.36.7" {
		t.Fatalf("SSHHost = %q, want 158.160.36.7", cfg.SSHHost)
	}
	if cfg.SSHPort != 22 {
		t.Fatalf("SSHPort = %d, want 22", cfg.SSHPort)
	}
	if cfg.RemoteDBPort != 5432 {
		t.Fatalf("RemoteDBPort = %d, want 5432", cfg.RemoteDBPort)
	}
}

func TestParseRemoteURLWithPostgresPort(t *testing.T) {
	cfg, err := ParseRemoteURL("ssh://user@host.example?postgres_port=5433&postgres_host=db")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.RemoteDBHost != "db" {
		t.Fatalf("RemoteDBHost = %q, want db", cfg.RemoteDBHost)
	}
	if cfg.RemoteDBPort != 5433 {
		t.Fatalf("RemoteDBPort = %d, want 5433", cfg.RemoteDBPort)
	}
}

func TestParseRemoteURLInvalidScheme(t *testing.T) {
	_, err := ParseRemoteURL("http://example.com")
	if err == nil {
		t.Fatal("expected error for non-ssh scheme")
	}
}
