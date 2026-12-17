# McHarbor compared

How McHarbor compares with Arcane, Portainer and Dockhand, and who needs a licence to run it.

## How to read the table

- The McHarbor column lists what McHarbor 2026.12.02 ships. Every row is in the [README](../../README.md) or in these docs.
- Competitor cells reflect vendor documentation, repositories and pricing pages read on 2026-12-16 (sources listed below). Vendors change; check them. "not verified" means we did not confirm it, not that it is absent.
- A feature McHarbor does not ship has no row here.

## Comparison

| | McHarbor 2026.12.02 | Arcane | Portainer (CE and Business) | Dockhand |
|---|---|---|---|---|
| Licence | McHarbor License: free for personal and homelab use, licence needed for commercial use (see below) | BSD-3, free | not verified | BSL |
| Price | Commercial licence on request: info@mcsparrow.eu | Free | not verified | $499 per host per year for business |
| Kubernetes | Yes, with the Kubernetes plugin | No | not verified | not verified |
| Docker Swarm | Yes, with the Swarm plugin | Yes | not verified | not verified |
| Podman | Yes, over its Docker-compatible socket; pods and quadlets with the Podman plugin | Yes | not verified | not verified |
| Virtual machines (KVM) and system containers (LXC) | Yes, with the Virtual Machines and System Containers plugins | not verified | not verified | not verified |
| GitOps | Yes: two-way commits to the repository, builds from Git, preview environments (routing not automatic) | Yes | not verified | not verified |
| SSO / OIDC | Yes: Entra ID, OIDC, Google, LDAP and SAML identity plugins | OIDC, free | SSO is behind the paid tier | not verified |
| Roles and RBAC | Yes: roles, per-environment and per-stack scopes, attribute-based policies | 6 roles | RBAC is behind the paid tier | not verified |
| Audit log | Yes: hash-chained, with a scheduled verifier and signed exports | not verified | Audit is behind the paid tier | not verified |
| Approvals and SCIM | Yes: approvals for destructive actions, break-glass access, SCIM provisioning | not verified | not verified | not verified |
| Vulnerability scanning | Yes: Trivy and Grype for SBOMs, scanner plugins, and a scan gate on updates | Scheduled Trivy scans | not verified | Scan-gated updates |
| Update gating | Update policies with a minimum image age and a scan gate | not verified | not verified | Scan-gated update, with rollback |
| Secrets | Built-in encrypted vault with `${secret:NAME}` references | not verified | not verified | External secret managers |
| Remote hosts behind NAT | Outbound agent over WebSocket | not verified | not verified | Hawser edge agents |
| Mobile | Installable phone view (PWA) | Beta mobile app | not verified | not verified |
| Status pages and incidents | Yes: public status pages, incidents, runbooks | not verified | not verified | not verified |

Where Portainer says "behind the paid tier", the sources show the feature paywalled and do not separate Business from other paid editions.

### Sources

Arcane: project site and repository. Dockhand: project site, repository and pricing page. Portainer: product site, documentation and pricing page. McHarbor: this repository's README and documentation.

## Licence FAQ

McHarbor uses the McHarbor License. The full text is in [LICENSE](../../LICENSE). McHarbor is not open source: you can read the source, but use, copying and changes are limited by LICENSE.

| Licence in LICENSE | Who | Cost |
|---|---|---|
| Free License: Personal, Homelab and Non-Commercial Use | Personal use on your own machines, homelab and self-hosting, education, research and learning, non-profit organisations, evaluating McHarbor | Free |
| Commercial License: Business and Commercial Use | A company, agency or for-profit organisation; infrastructure that generates revenue; a product or service you sell; any environment where McHarbor supports commercial operations | Commercial licence |

The free licence has limits. You must keep the copyright notices and licence text, and you may not sell, sublicense or redistribute McHarbor as part of a commercial product.

### I am a freelancer or run a small business and run McHarbor for clients. Do I need a licence?

Running McHarbor for clients is providing a paid service or supporting commercial operations (LICENSE sections 1 and 2), so you need a commercial licence.

### What happens if I use McHarbor commercially and do not buy a licence?

If commercial use without a licence is found, LICENSE gives you 30 days to buy one or stop.

### Does anything switch off if I have no licence, or if my licence expires?

No. Licensing never switches anything off: licence state does not disable anything that runs.

### How do I get a licence?

Write to [info@mcsparrow.eu](mailto:info@mcsparrow.eu).
