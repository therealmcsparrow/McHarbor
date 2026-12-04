// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package activity

// OfflineClassifier classifies the Docker events an agent buffered while offline the
// way the live collector does, for the agent module's replay path, which never imports this one.
type OfflineClassifier struct{}

// SubjectTypeForDockerEvent returns the activity subject type for a Docker event type.
func (OfflineClassifier) SubjectTypeForDockerEvent(eventType string) (string, bool) {
	return SubjectTypeForDockerEvent(eventType)
}

// LifecycleSeverity returns the (severity, state) pair for an event.
func (OfflineClassifier) LifecycleSeverity(eventType, action string) (string, string) {
	return LifecycleSeverity(eventType, action)
}
