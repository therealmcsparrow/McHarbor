// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"github.com/therealmcsparrow/mcharbor/core/capacity"
)

// sameFilesystemUsedSlack is how far two readings of one filesystem may drift
// apart between their statfs calls and still count as the same disk.
const sameFilesystemUsedSlack = 64 << 20

// mountReadings turns a host reading's per-mount list into capacity readings, one
// per mount besides the root, which the rootfs subject already records.
//
// A mount whose total equals the root's and whose used bytes sit within the slack
// of it is the root's own disk seen through a bind mount (inside the container the
// data directory and the Docker data root share one disk behind an overlay root,
// each with its own mountinfo device id), so it is dropped to keep one disk from
// alerting twice.
func mountReadings(envID string, usage HostFSUsage) []capacity.Reading {
	var out []capacity.Reading
	for _, m := range usage.Mounts {
		if m.Path == "" || m.Path == "/" || m.Total <= 0 {
			continue
		}
		if sameFilesystem(usage.Total, usage.Used, m.Total, m.Used) {
			continue
		}
		out = append(out, capacity.Reading{
			EnvironmentID: envID,
			SubjectKind:   capacity.KindMount,
			SubjectID:     m.Path,
			SubjectName:   m.Path,
			UsedBytes:     m.Used,
			TotalBytes:    m.Total,
		})
	}
	return out
}

// sameFilesystem reports two readings that are one disk: equal size and used
// bytes within the slack.
func sameFilesystem(totalA, usedA, totalB, usedB int64) bool {
	if totalA <= 0 || totalA != totalB {
		return false
	}
	d := usedA - usedB
	if d < 0 {
		d = -d
	}
	return d <= sameFilesystemUsedSlack
}
