// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package unseal holds the crypto and formats of the optional vault seal: the master key wrapped in
// envelopes (passphrase via Argon2id, Shamir quorum key, recovery key, auto-unseal file key), the
// master check, the recovery-key, share and auto-unseal file formats, and the seal tables. It is core,
// not a module, because the boot decision runs before any module mounts. It never logs or returns
// secret material; every error names what failed, never the value.
//
// Layer: platform.
package unseal
