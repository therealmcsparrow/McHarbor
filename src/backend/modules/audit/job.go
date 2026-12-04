// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package audit

import "github.com/therealmcsparrow/mcharbor/core/module"

// LogForwarderJobKey carries the audit log forwarder; the platform builds it because the
// logging service is shared, and this module starts it once every module has mounted.
var LogForwarderJobKey = module.NewKey[module.Job]("audit.log_forwarder")

// HashVerifierJobKey carries the audit hash-chain verifier, started and stopped like the forwarder.
var HashVerifierJobKey = module.NewKey[module.Job]("audit.hash_verifier")

// init registers both job modules, so deleting this package also stops them from running.
func init() {
	module.Register(module.RunJob("audit.log_forwarder", LogForwarderJobKey))
	module.Register(module.RunJob("audit.hash_verifier", HashVerifierJobKey))
}
