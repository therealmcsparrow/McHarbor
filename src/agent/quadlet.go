// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

// quadletNamePattern is the host's (core/agent/podman.go): a .container, .pod or .kube file
// name with no path separator, so it can never leave the quadlet directory.
var quadletNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}\.(container|pod|kube)$`)

const (
	// quadletCommandTimeout bounds every systemctl call; start and stop are queued with
	// --no-block, so none of them waits for an image pull.
	quadletCommandTimeout = 30 * time.Second
	// quadletMaxUnits bounds a listing, so a directory full of files cannot grow the reply.
	quadletMaxUnits = 500
)

// errQuadletInvalid is any name, verb or file the agent refuses to act on.
var errQuadletInvalid = errors.New("invalid quadlet request")

// quadletRunner runs one command under a timeout and returns its capped output.
type quadletRunner func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, bool, error)

// quadletExecutor manages the unit files in one quadlet directory: rootful
// (/etc/containers/systemd, system manager) or rootless (~/.config/containers/systemd,
// `systemctl --user`).
type quadletExecutor struct {
	dir  string
	user bool
	run  quadletRunner
}

// quadletServiceName is the unit systemd's quadlet generator makes from a file: a .pod gains
// a -pod suffix so it cannot collide with a container of the same name.
func quadletServiceName(name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if ext == ".pod" {
		return base + "-pod.service"
	}
	return base + ".service"
}

func quadletRefusal(code string, err error) *PodmanPayload {
	return &PodmanPayload{ErrorCode: code, Error: err.Error()}
}

// execute runs one quadlet_request. Every name is checked before the file system or
// systemctl is touched.
func (q *quadletExecutor) execute(ctx context.Context, req PodmanPayload) *PodmanPayload {
	var reply *PodmanPayload
	switch req.Operation {
	case "list":
		reply = q.list(ctx)
	case "reload":
		reply = q.systemctl(ctx, "daemon-reload")
	case "read", "write", "remove", "start", "stop":
		if !quadletNamePattern.MatchString(req.Name) {
			return quadletRefusal(QuadletErrInvalid, fmt.Errorf("%w: unit name %q", errQuadletInvalid, req.Name))
		}
		switch req.Operation {
		case "read":
			reply = q.read(req.Name)
		case "write":
			reply = q.write(ctx, req.Name, req.Content, req.AllowShadow)
		case "remove":
			reply = q.remove(req.Name)
		default:
			reply = q.systemctl(ctx, "--no-block", req.Operation, "--", quadletServiceName(req.Name))
		}
	default:
		return quadletRefusal(QuadletErrInvalid, fmt.Errorf("%w: operation %q", errQuadletInvalid, req.Operation))
	}
	reply.Operation, reply.Name, reply.Rootless = req.Operation, req.Name, q.user
	return reply
}

// regularUnit lstats name in the directory and refuses anything but a regular file: the
// agent is root, and a planted symlink would otherwise redirect a read, write or removal.
func (q *quadletExecutor) regularUnit(name string) (string, os.FileInfo, *PodmanPayload) {
	path := filepath.Join(q.dir, name)
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, nil, quadletRefusal(QuadletErrNotFound, fmt.Errorf("quadlet %s does not exist", name))
	case err != nil:
		return path, nil, quadletRefusal(QuadletErrFailed, err)
	case !info.Mode().IsRegular():
		return path, nil, quadletRefusal(QuadletErrInvalid, fmt.Errorf("%w: %s is not a regular file", errQuadletInvalid, name))
	}
	return path, info, nil
}

func (q *quadletExecutor) list(ctx context.Context) *PodmanPayload {
	entries, err := os.ReadDir(q.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return &PodmanPayload{Success: true, Units: []QuadletUnit{}}
	}
	if err != nil {
		return quadletRefusal(QuadletErrFailed, err)
	}
	units := []QuadletUnit{}
	for _, e := range entries {
		if len(units) >= quadletMaxUnits {
			break
		}
		if !e.Type().IsRegular() || !quadletNamePattern.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		units = append(units, QuadletUnit{
			Name: e.Name(), Service: quadletServiceName(e.Name()), Size: info.Size(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Name < units[j].Name })
	q.fillStates(ctx, units)
	return &PodmanPayload{Success: true, Units: units}
}

// fillStates asks systemd for every unit's ActiveState in one call. A failure leaves the
// states empty rather than failing the listing: the files are still worth showing.
func (q *quadletExecutor) fillStates(ctx context.Context, units []QuadletUnit) {
	if len(units) == 0 {
		return
	}
	args := q.args("show", "--property=Id,ActiveState", "--")
	for _, u := range units {
		args = append(args, u.Service)
	}
	out, _, err := q.run(ctx, quadletCommandTimeout, "systemctl", args...)
	if err != nil {
		return
	}
	states := map[string]string{}
	var id string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		switch {
		case !ok:
			id = ""
		case k == "Id":
			id = v
		case k == "ActiveState" && id != "":
			states[id] = v
		}
	}
	for i := range units {
		units[i].ActiveState = states[units[i].Service]
	}
}

func (q *quadletExecutor) read(name string) *PodmanPayload {
	path, info, refused := q.regularUnit(name)
	if refused != nil {
		return refused
	}
	if info.Size() > QuadletMaxContent {
		return quadletRefusal(QuadletErrInvalid, fmt.Errorf("%w: %s is over %d bytes", errQuadletInvalid, name, QuadletMaxContent))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return quadletRefusal(QuadletErrFailed, err)
	}
	return &PodmanPayload{Success: true, Content: string(data)}
}

// write replaces the unit through a temporary file and a rename, so a reader never sees a
// half-written unit and an existing symlink is refused rather than written through.
func (q *quadletExecutor) write(ctx context.Context, name, content string, allowShadow bool) *PodmanPayload {
	if len(content) > QuadletMaxContent || !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return quadletRefusal(QuadletErrInvalid, fmt.Errorf("%w: content is over %d bytes or not text", errQuadletInvalid, QuadletMaxContent))
	}
	if !allowShadow {
		if refused := q.shadowedUnit(ctx, name); refused != nil {
			return refused
		}
	}
	if err := os.MkdirAll(q.dir, 0o755); err != nil {
		return quadletRefusal(QuadletErrFailed, err)
	}
	path, _, refused := q.regularUnit(name)
	if refused != nil && refused.ErrorCode != QuadletErrNotFound {
		return refused
	}
	tmp, err := os.CreateTemp(q.dir, ".mcharbor-quadlet-*")
	if err != nil {
		return quadletRefusal(QuadletErrFailed, err)
	}
	tmpName := tmp.Name()
	_, werr := tmp.WriteString(content)
	err = errors.Join(werr, tmp.Close())
	if err == nil {
		err = os.Chmod(tmpName, 0o644)
	}
	if err == nil {
		err = os.Rename(tmpName, path)
	}
	if err != nil {
		if rmErr := os.Remove(tmpName); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			err = errors.Join(err, rmErr)
		}
		return quadletRefusal(QuadletErrFailed, err)
	}
	return &PodmanPayload{Success: true}
}

// shadowedUnit refuses a unit whose generated service already exists on this host and was
// not generated from this directory: the generator's output outranks /usr/lib/systemd, so
// a quadlet named sshd.container would replace the host's sshd. A systemd that cannot
// answer refuses the write too, since the agent then cannot tell.
func (q *quadletExecutor) shadowedUnit(ctx context.Context, name string) *PodmanPayload {
	svc := quadletServiceName(name)
	out, _, err := q.run(ctx, quadletCommandTimeout, "systemctl",
		q.args("show", "--property=LoadState,FragmentPath,SourcePath", "--", svc)...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return quadletRefusal(QuadletErrFailed, fmt.Errorf("systemctl show %s: %s", svc, msg))
	}
	props := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			props[k] = v
		}
	}
	load, ok := props["LoadState"]
	if !ok {
		return quadletRefusal(QuadletErrFailed, fmt.Errorf("systemctl show %s reported no LoadState", svc))
	}
	if load == "not-found" && props["FragmentPath"] == "" {
		return nil
	}
	if src := props["SourcePath"]; src != "" && filepath.Dir(src) == filepath.Clean(q.dir) &&
		quadletNamePattern.MatchString(filepath.Base(src)) {
		return nil
	}
	where := props["FragmentPath"]
	if where == "" {
		where = load
	}
	return quadletRefusal(QuadletErrShadowsUnit, fmt.Errorf("%s already exists on this host (%s)", svc, where))
}

func (q *quadletExecutor) remove(name string) *PodmanPayload {
	path, _, refused := q.regularUnit(name)
	if refused != nil {
		return refused
	}
	if err := os.Remove(path); err != nil {
		return quadletRefusal(QuadletErrFailed, err)
	}
	return &PodmanPayload{Success: true}
}

func (q *quadletExecutor) args(args ...string) []string {
	if q.user {
		return append([]string{"--user"}, args...)
	}
	return args
}

func (q *quadletExecutor) systemctl(ctx context.Context, args ...string) *PodmanPayload {
	out, _, err := q.run(ctx, quadletCommandTimeout, "systemctl", q.args(args...)...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return &PodmanPayload{ErrorCode: QuadletErrFailed, Error: "systemctl: " + msg}
	}
	return &PodmanPayload{Success: true}
}

// handleQuadletRequest answers one quadlet_request; a host that cannot run quadlets says so
// with QuadletErrUnsupported rather than acting on the wrong systemd.
func (a *Agent) handleQuadletRequest(ctx context.Context, conn *websocket.Conn, reqID string, req PodmanPayload) {
	var reply *PodmanPayload
	executor, err := newQuadletExecutor()
	if err != nil {
		reply = &PodmanPayload{Operation: req.Operation, Name: req.Name, ErrorCode: QuadletErrUnsupported, Error: err.Error()}
	} else {
		reply = executor.execute(ctx, req)
	}
	writeMu.Lock()
	werr := conn.WriteJSON(WSMessage{Type: MsgQuadletResponse, ID: reqID, Podman: reply})
	writeMu.Unlock()
	if werr != nil {
		a.logger.Warn("quadlet: sending the reply failed", "op", req.Operation, "error", werr)
	}
}
