package remotetunnel

import (
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// Config holds SSH tunnel settings parsed from a remote URL.
type Config struct {
	SSHUser      string
	SSHHost      string
	SSHPort      int
	RemoteDBHost string
	RemoteDBPort int
}

// ParseRemoteURL parses ssh://user@host[:port][?postgres_host=...&postgres_port=...].
func ParseRemoteURL(raw string) (Config, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Config{}, fmt.Errorf("parse remote URL: %w", err)
	}
	if u.Scheme != "ssh" {
		return Config{}, fmt.Errorf("remote URL must use ssh:// scheme, got %q", u.Scheme)
	}

	cfg := Config{
		SSHHost:      u.Hostname(),
		SSHPort:      22,
		RemoteDBHost: "127.0.0.1",
		RemoteDBPort: 5432,
	}
	if u.User != nil {
		cfg.SSHUser = u.User.Username()
	}
	if port := u.Port(); port != "" {
		p, err := strconv.Atoi(port)
		if err != nil {
			return Config{}, fmt.Errorf("invalid ssh port %q: %w", port, err)
		}
		cfg.SSHPort = p
	}
	if cfg.SSHHost == "" {
		return Config{}, fmt.Errorf("remote URL must include a host")
	}

	q := u.Query()
	if v := q.Get("postgres_host"); v != "" {
		cfg.RemoteDBHost = v
	}
	if v := q.Get("postgres_port"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid postgres_port %q: %w", v, err)
		}
		cfg.RemoteDBPort = p
	}

	return cfg, nil
}

func sshTarget(cfg Config) string {
	if cfg.SSHUser != "" {
		return cfg.SSHUser + "@" + cfg.SSHHost
	}
	return cfg.SSHHost
}

func findFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func waitForPort(port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("local tunnel port %d did not become ready within %s", port, timeout)
}

func setDBEnvFromTunnel(localPort int) {
	dbName := os.Getenv("DB_NAME")
	if dbName == "" {
		dbName = "dashboard"
	}
	dbPassword := os.Getenv("DB_PASSWORD")
	if dbPassword == "" {
		dbPassword = "postgres"
	}
	dbUser := os.Getenv("DB_USER")
	if dbUser == "" {
		dbUser = "postgres"
	}

	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(dbUser, dbPassword),
		Host:     fmt.Sprintf("127.0.0.1:%d", localPort),
		Path:     "/" + dbName,
		RawQuery: "sslmode=disable",
	}
	os.Setenv("DATABASE_URL", u.String())
}

// StartPostgresTunnel opens ssh -L localPort:remoteDB:remotePort and sets DATABASE_URL when unset.
func StartPostgresTunnel(remoteURL string) (func(), error) {
	cfg, err := ParseRemoteURL(remoteURL)
	if err != nil {
		return nil, err
	}

	localPort, err := findFreePort()
	if err != nil {
		return nil, fmt.Errorf("find local port: %w", err)
	}

	forward := fmt.Sprintf("%d:%s:%d", localPort, cfg.RemoteDBHost, cfg.RemoteDBPort)
	args := []string{
		"-N",
		"-L", forward,
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=15",
	}
	if cfg.SSHPort != 22 {
		args = append(args, "-p", strconv.Itoa(cfg.SSHPort))
	}
	args = append(args, sshTarget(cfg))

	cmd := exec.Command("ssh", args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start ssh tunnel: %w", err)
	}

	if err := waitForPort(localPort, 15*time.Second); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("ssh tunnel failed: %w", err)
	}

	if os.Getenv("DATABASE_URL") == "" {
		setDBEnvFromTunnel(localPort)
	}

	log.Printf(
		"SSH tunnel: 127.0.0.1:%d -> %s:%d via %s",
		localPort,
		cfg.RemoteDBHost,
		cfg.RemoteDBPort,
		sshTarget(cfg),
	)

	cleanup := func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}
	return cleanup, nil
}
