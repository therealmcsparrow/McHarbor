// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// Forge names recorded on a push delivery.
const (
	forgeUnknown forgeKind = "unknown"
)

// How a push's changed paths were found.
const (
	changeModePayload = "payload"
	changeModeDiff    = "diff"
	changeModeAll     = "all"
)

// Forges cap a push payload at 20 commits and 2,048 files a commit, so a payload that
// reaches either limit may be missing paths.
const (
	forgeCommitCap = 20
	forgeFileCap   = 2048
)

// ErrPushPayload reports a push body that is not a push event McHarbor can read.
var ErrPushPayload = errors.New("gitops: the push payload could not be read")

// PushEvent is the forge-neutral reading of one push delivery.
type PushEvent struct {
	Forge      forgeKind
	DeliveryID string
	Ref        string
	Branch     string
	Before     string
	After      string
	Forced     bool
	Deleted    bool
	// Ignored is set for an event that is not a branch push (a ping, a tag, a deletion).
	Ignored string
	// Paths are the changed paths the payload listed.
	Paths []string
	// Truncated means the payload may not list every changed path.
	Truncated bool
}

// UnknownBefore reports that the push has no usable before commit, so a diff cannot be taken.
func (e PushEvent) UnknownBefore() bool {
	return !fullSHA.MatchString(e.Before) || isZeroSHA(e.Before)
}

func isZeroSHA(s string) bool { return strings.Trim(s, "0") == "" }

type pushCommit struct {
	Added    []string `json:"added"`
	Modified []string `json:"modified"`
	Removed  []string `json:"removed"`
}

type pushBody struct {
	Ref         string       `json:"ref"`
	Before      string       `json:"before"`
	After       string       `json:"after"`
	Forced      bool         `json:"forced"`
	Deleted     bool         `json:"deleted"`
	ObjectKind  string       `json:"object_kind"`
	CheckoutSHA string       `json:"checkout_sha"`
	TotalCount  int          `json:"total_commits_count"`
	Commits     []pushCommit `json:"commits"`
}

// detectForge names the forge from the event header it sent.
func detectForge(h http.Header) forgeKind {
	switch {
	case h.Get("X-Gitlab-Event") != "":
		return forgeGitLab
	case h.Get("X-Gitea-Event") != "":
		return forgeGitea
	case h.Get("X-GitHub-Event") != "":
		return forgeGitHub
	default:
		return forgeUnknown
	}
}

// deliveryIDOf reads the id a forge stamps on a delivery; GitLab only sends one on newer releases.
func deliveryIDOf(h http.Header) string {
	for _, name := range []string{"X-GitHub-Delivery", "X-Gitea-Delivery", "X-Gitlab-Event-UUID"} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			if len(v) > 128 {
				v = v[:128]
			}
			return v
		}
	}
	return ""
}

// parsePushEvent reads a GitHub, Gitea or GitLab push body. The headers decide the forge and
// whether the event is a push at all; a body that is not JSON is an error, any other event is
// reported as ignored so the forge's delivery log stays green.
func parsePushEvent(h http.Header, body []byte) (PushEvent, error) {
	ev := PushEvent{Forge: detectForge(h), DeliveryID: deliveryIDOf(h)}
	switch ev.Forge {
	case forgeGitLab:
		if kind := h.Get("X-Gitlab-Event"); kind != "Push Hook" {
			ev.Ignored = "event " + kind + " is not a push"
			return ev, nil
		}
	case forgeGitea, forgeGitHub:
		name := h.Get("X-Gitea-Event")
		if ev.Forge == forgeGitHub {
			name = h.Get("X-GitHub-Event")
		}
		if name != "push" {
			ev.Ignored = "event " + name + " is not a push"
			return ev, nil
		}
	}
	var b pushBody
	if err := json.Unmarshal(body, &b); err != nil {
		return ev, fmt.Errorf("%w: %w", ErrPushPayload, err)
	}
	if ev.Forge == forgeUnknown && b.ObjectKind != "" && b.ObjectKind != "push" {
		ev.Ignored = "object kind " + b.ObjectKind + " is not a push"
		return ev, nil
	}
	if b.Ref == "" {
		return ev, fmt.Errorf("%w: no ref", ErrPushPayload)
	}
	ev.Ref, ev.Before, ev.After, ev.Forced = b.Ref, strings.ToLower(b.Before), strings.ToLower(b.After), b.Forced
	if ev.After == "" {
		ev.After = strings.ToLower(b.CheckoutSHA)
	}
	ev.Deleted = b.Deleted || (ev.After != "" && isZeroSHA(ev.After))
	branch, ok := strings.CutPrefix(b.Ref, "refs/heads/")
	if !ok {
		ev.Ignored = "ref " + b.Ref + " is not a branch"
		return ev, nil
	}
	ev.Branch = branch
	if ev.Deleted {
		ev.Ignored = "the branch was deleted"
		return ev, nil
	}
	if !fullSHA.MatchString(ev.After) {
		return ev, fmt.Errorf("%w: no after commit", ErrPushPayload)
	}
	seen := map[string]bool{}
	for _, c := range b.Commits {
		listed := len(c.Added) + len(c.Modified) + len(c.Removed)
		if listed >= forgeFileCap {
			ev.Truncated = true
		}
		for _, list := range [][]string{c.Added, c.Modified, c.Removed} {
			for _, p := range list {
				if p = normalizeRepoPath(p); p != "" && !seen[p] {
					seen[p] = true
					ev.Paths = append(ev.Paths, p)
				}
			}
		}
	}
	if len(b.Commits) >= forgeCommitCap || b.TotalCount > len(b.Commits) {
		ev.Truncated = true
	}
	// A push that moves the branch without listing a commit (a new branch over old commits, a
	// merge the forge folded) leaves nothing to read paths from.
	if len(b.Commits) == 0 && !ev.UnknownBefore() && ev.Before != ev.After {
		ev.Truncated = true
	}
	return ev, nil
}

// normalizeRepoPath makes a payload path comparable to a stored one.
func normalizeRepoPath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	p = strings.TrimPrefix(p, "./")
	return strings.TrimPrefix(path.Clean("/"+p), "/")
}

const (
	maxWatchPaths  = 20
	maxWatchLength = 200
)

// ErrWatchPathInvalid refuses a watched-path glob that is not a repository-relative pattern.
var ErrWatchPathInvalid = errors.New("gitops: a watched path must be a relative pattern inside the repository")

// cleanWatchPaths trims, de-duplicates and validates the extra globs a stack watches.
func cleanWatchPaths(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		p := strings.TrimSpace(strings.ReplaceAll(raw, `\`, "/"))
		if p == "" {
			continue
		}
		if len(p) > maxWatchLength || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\x00\n\r") {
			return nil, ErrWatchPathInvalid
		}
		for _, part := range strings.Split(p, "/") {
			if part == ".." || strings.EqualFold(part, ".git") {
				return nil, ErrWatchPathInvalid
			}
		}
		p = strings.TrimPrefix(p, "./")
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) > maxWatchPaths {
		return nil, ErrWatchPathInvalid
	}
	return out, nil
}

// globRegexp turns a watched-path glob into an anchored expression: "**" crosses folders, "*"
// and "?" stay inside one, and a trailing "/" watches the folder.
func globRegexp(glob string) (*regexp.Regexp, error) {
	if strings.HasSuffix(glob, "/") {
		glob += "**"
	}
	var sb strings.Builder
	sb.WriteString("^")
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				i++
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					sb.WriteString("(?:.*/)?")
				} else {
					sb.WriteString(".*")
				}
			} else {
				sb.WriteString("[^/]*")
			}
		case '?':
			sb.WriteString("[^/]")
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString("$")
	return regexp.Compile(sb.String())
}

// pathWatched reports whether any changed path matches one of the globs.
func pathWatched(globs, changed []string) bool {
	for _, g := range globs {
		re, err := globRegexp(g)
		if err != nil {
			continue
		}
		for _, p := range changed {
			if re.MatchString(p) {
				return true
			}
		}
	}
	return false
}

// pathsAffectStack reports whether a changed path is the stack's compose or env file, sits under
// the compose file's folder, or matches an extra watched glob.
func pathsAffectStack(src StackSource, changed []string) bool {
	dir := path.Dir(src.ComposePath)
	for _, p := range changed {
		if p == src.ComposePath || (src.EnvPath != "" && p == src.EnvPath) {
			return true
		}
		if dir == "." || strings.HasPrefix(p, dir+"/") {
			return true
		}
	}
	return pathWatched(src.WatchPaths, changed)
}
