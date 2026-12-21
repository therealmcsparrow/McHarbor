// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

// digestChannelLimits is the longest digest body, in characters, each channel type accepts, with
// headroom for the title. A channel plugin declares no maximum message size (its capabilities
// carry only attachment support, and adding one would change the plugin ABI), so the limits the
// providers publish are kept here; a type with no entry takes digestMaxBody.
var digestChannelLimits = map[string]int{
	"discord":  1900,
	"slack":    2900,
	"telegram": 3900,
	"whatsapp": 3900,
	"ntfy":     3900,
	"teams":    6000,
	"smtp":     20000,
	"exchange": 20000,
	"gmail":    20000,
}

// digestBodyLimit returns the body cap for one channel type.
func digestBodyLimit(channelType string) int {
	if limit, ok := digestChannelLimits[channelType]; ok {
		return limit
	}
	return digestMaxBody
}
