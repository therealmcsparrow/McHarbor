// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/therealmcsparrow/mcharbor/core/demo" // layer exception: demo mode is a process-wide boot fact every pool must honour, including pools a plugin builds; a constructor option would fail open for a pool built without it
	"os"
	"strings"

	"github.com/moby/moby/client"
)

// Connection represents a resolved Docker connection configuration.
type Connection struct {
	Type    string // socket, tcp, tls, ssh
	Host    string // Docker host URL (e.g., unix:///var/run/docker.sock, tcp://host:2375)
	TLSCa   string
	TLSCert string
	TLSKey  string
	Runtime string // docker
}

var commonDockerSockets = []string{
	"/var/run/docker.sock",
	"/run/docker.sock",
	"/Users/.docker/run/docker.sock",
	"/home/.docker/run/docker.sock",
}

// DetectDockerSocket tries to find a Docker socket on the system.
func DetectDockerSocket() string {
	envHost := os.Getenv("DOCKER_HOST")
	if envHost != "" && strings.HasPrefix(envHost, "unix://") {
		path := strings.TrimPrefix(envHost, "unix://")
		if fileExists(path) {
			return path
		}
	}

	for _, path := range commonDockerSockets {
		if fileExists(path) {
			return path
		}
	}
	return ""
}

// DetectSocketFor finds the local socket for a runtime; a Podman environment with no stored path
// searches the rootful and rootless Podman locations instead of Docker's.
func DetectSocketFor(runtime string) string {
	if runtime == RuntimePodman {
		return DetectPodmanSocket()
	}
	return DetectDockerSocket()
}

// DetectAnySocket returns the first found Docker socket.
func DetectAnySocket() (path string, runtime string) {
	if p := DetectDockerSocket(); p != "" {
		return p, "docker"
	}
	return "", ""
}

// resolveConnection resolves the Docker connection for the given environment ID.
func (p *ClientPool) resolveConnection(ctx context.Context, envID string) (*Connection, error) {
	if envID == "default" || envID == "" {
		return p.resolveDefault()
	}

	// Look up environment from database
	var connType, socketPath, host, sshHost, sshUser, runtime, name sql.NullString
	var port, sshPort sql.NullInt64
	var stored tlsColumns

	err := p.db.QueryRowContext(ctx,
		`SELECT connection_type, socket_path, host, port, tls_ca, tls_cert, tls_key,
		        tls_ca_secret_id, tls_cert_secret_id, tls_key_secret_id,
		        ssh_host, ssh_port, ssh_user, runtime, name
		 FROM environments WHERE id = ?`, envID,
	).Scan(&connType, &socketPath, &host, &port, &stored.ca, &stored.cert, &stored.key,
		&stored.caLink, &stored.certLink, &stored.keyLink, &sshHost, &sshPort, &sshUser, &runtime, &name)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("environment not found: %s", envID)
	}
	if err != nil {
		return nil, fmt.Errorf("querying environment: %w", err)
	}

	ct := connType.String
	// Demo mode runs every environment through an in-process simulated agent;
	// any other connection type would reach a real daemon, so it is refused.
	if demo.Active() && ct != "agent" {
		return nil, fmt.Errorf("environment %s is not a demo environment", envID)
	}
	conn := &Connection{Type: ct, Runtime: RuntimeDocker}
	if runtime.String == RuntimePodman {
		conn.Runtime = RuntimePodman
	}

	switch ct {
	case "socket":
		sock := socketPath.String
		if sock == "" {
			sock = DetectSocketFor(conn.Runtime)
			if sock == "" {
				sock = "/var/run/docker.sock"
				if conn.Runtime == RuntimePodman {
					sock = "/run/podman/podman.sock"
				}
			}
		}
		conn.Host = "unix://" + sock

	case "tcp":
		h := host.String
		p := int(port.Int64)
		if p == 0 {
			p = 2375
		}
		conn.Host = fmt.Sprintf("tcp://%s:%d", h, p)

	case "tls":
		h := host.String
		tlsPort := int(port.Int64)
		if tlsPort == 0 {
			tlsPort = 2376
		}
		conn.Host = fmt.Sprintf("tcp://%s:%d", h, tlsPort)
		if err := p.openTLS(ctx, envID, name.String, stored, conn); err != nil {
			return nil, err
		}

	case "ssh":
		h := sshHost.String
		u := sshUser.String
		sp := int(sshPort.Int64)
		if sp == 0 {
			sp = 22
		}
		conn.Host = fmt.Sprintf("ssh://%s@%s:%d", u, h, sp)

	case "agent":
		return nil, fmt.Errorf("agent not connected for environment %s; ensure the agent is running on the remote host", envID)

	default:
		return nil, fmt.Errorf("unsupported connection type: %s", ct)
	}

	return conn, nil
}

// resolveDefault falls back to local socket auto-detection.
// DB-based default resolution is handled by resolveDefaultEnvID in client.go.
func (p *ClientPool) resolveDefault() (*Connection, error) {
	if demo.Active() {
		return nil, fmt.Errorf("no demo environment is available")
	}
	path, runtime := DetectAnySocket()
	if path != "" {
		return &Connection{
			Type:    "socket",
			Host:    "unix://" + path,
			Runtime: runtime,
		}, nil
	}

	return nil, fmt.Errorf("no Docker connection available; configure an environment or ensure a container socket is accessible")
}

// createClient creates a Docker SDK client from the connection config. A TLS connection gets
// its own HTTP client first, so WithHost then configures that client's transport.
func (c *Connection) createClient() (*client.Client, error) {
	var opts []client.Opt
	if c.Type == "tls" {
		httpClient, err := c.tlsHTTPClient()
		if err != nil {
			return nil, err
		}
		opts = append(opts, client.WithHTTPClient(httpClient))
	}
	if c.Host != "" {
		opts = append(opts, client.WithHost(c.Host))
	}
	return client.New(opts...)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
