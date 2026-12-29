# McHarbor

Your containers. Your clusters. Your rules.

McHarbor is a self-hosted control plane for Docker environments, extendable to Kubernetes and Swarm through
plugins: container management, remote hosts through an outbound agent, dashboards, workflow automation,
role-based access control and an audit log, in one platform that you run yourself.

This repository holds the **releases**, the changelog and the deployment templates. The source code is not public.

- [Latest release](https://github.com/therealmcsparrow/McHarbor/releases/latest)
- [Changelog](CHANGELOG.md)
- [Breaking changes](BREAKING-CHANGES.md), per version and build
- [Documentation](https://www.mcharbor.eu/docs)

## Install with Docker Compose

McHarbor needs Docker Engine 20.10+ with the Compose v2 plugin, and access to the host's Docker socket.

```yaml
services:
  mcharbor:
    image: ghcr.io/therealmcsparrow/mcharbor:latest
    container_name: mcharbor
    restart: unless-stopped
    ports:
      - "8705:8705"
    environment:
      - TLS_ENABLED=true
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - mcharbor-data:/app/data

volumes:
  mcharbor-data:
```

```bash
docker compose up -d
```

Open `https://<your-server-ip>:8705` and accept the self-signed certificate on first use.

Hardened Compose files, a Helm chart, Kubernetes manifests and reverse proxy examples are in [`deploy/`](deploy).

## Install on Linux without a container

Each [release](https://github.com/therealmcsparrow/McHarbor/releases/latest) has a `.deb`, an `.rpm` and a tarball
for x86-64. See the [installation guide](https://www.mcharbor.eu/docs/getting-started/installation).

## Help

- **Bugs and feature requests**: [open an issue](https://github.com/therealmcsparrow/McHarbor/issues/new/choose).
- **Questions and ideas**: [Discussions](https://github.com/therealmcsparrow/McHarbor/discussions).
- **Security problems**: email security@mcsparrow.eu, as [SECURITY.md](SECURITY.md) describes. Never open a public issue.

## Licence

McHarbor is free for personal, homelab and other non-commercial use. Business use needs a commercial licence:
info@mcsparrow.eu. See [LICENSE](LICENSE).
