// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

// codedDeployRefusal is a stack deploy refusal that names its i18n code and the arguments of its
// message, as the stacks module's hook refusals do; it is declared here so this module renders
// the message without importing the stacks module.
type codedDeployRefusal interface {
	error
	MsgCode() string
	MsgArgs() []any
}
