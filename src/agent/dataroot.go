// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// dataRootConfig is what the host last pushed, kept in <DataDir>/dataroot/config.json so a
// restarted agent applies the same root before the host reconnects.
type dataRootConfig struct {
	Root       string `json:"root"`
	GraceHours int    `json:"graceHours"`
	// Previous lists the roots the agent was configured with before Root, oldest first. A move
	// may only copy from one of them to Root, so a forged request cannot name any other folder.
	Previous []string `json:"previous,omitempty"`
}

// dataRootMaxPreviousRoots bounds the roots history; the oldest entry drops out first, unless an
// unfinished journal item still names it (its delete or rollback needs it).
const dataRootMaxPreviousRoots = 16

// dataRootState holds the agent's active data root and serves the data_root_request ops.
type dataRootState struct {
	mu          sync.Mutex
	logger      *slog.Logger
	dataDir     string
	composeDir  string
	envRoot     string
	installKind string
	hostRoot    string
	extraDeny   []string
	// pushed is nil until the host has sent a config; an explicit clear is a pushed "".
	pushed *dataRootConfig
	newFS  func(hostRoot string) (dataRootFS, error)
	// newMover opens the move engine; nil (a test of the journal alone) refuses every copy.
	newMover func(hostRoot string) (dataRootMover, error)
	// busy holds the move items an op is working on, guarded by mu.
	busy map[string]bool
	// dockerRoot asks the daemon for its DockerRootDir; nil (the helper CLI) skips the check.
	dockerRoot func(ctx context.Context) string
	// noWriteProbe is the one-shot helper's --no-write-probe: it sees the host read-only, so
	// validation skips the probe write and a plan its throughput probe; the host probes after.
	noWriteProbe bool
}

// newDataRootState loads the persisted config; an unreadable one is logged and ignored,
// so the agent falls back to MCHARBOR_DATA_ROOT until the host pushes again.
func newDataRootState(cfg Config, installKind string, logger *slog.Logger) *dataRootState {
	s := &dataRootState{
		logger:      logger,
		dataDir:     cfg.DataDir,
		composeDir:  cfg.ComposeDir,
		envRoot:     strings.TrimSpace(cfg.DataRoot),
		installKind: installKind,
		hostRoot:    "/",
		newFS:       newDataRootFS,
		newMover:    newDataRootMover,
		dockerRoot:  dataRootDockerRootLookup(cfg.DockerHost, logger),
	}
	for _, d := range []string{cfg.DataDir, cfg.ComposeDir} {
		if strings.HasPrefix(d, "/") {
			s.extraDeny = append(s.extraDeny, path.Clean(d))
		}
	}
	c, err := s.loadConfig()
	switch {
	case err != nil:
		logger.Warn("data root config unreadable; ignoring it", "path", s.configPath(), "error", err)
	case c != nil:
		s.pushed = c
	}
	return s
}

// loadConfig reads the persisted config; nil with no error when there is none.
func (s *dataRootState) loadConfig() (*dataRootConfig, error) {
	raw, err := os.ReadFile(s.configPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c dataRootConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// moveRootsConfig returns the root the agent applies now and the roots it applied before. The
// one-shot CLI has no pushed config in memory, so it reads the one persisted under --data-dir.
func (s *dataRootState) moveRootsConfig() (string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pushed == nil && s.dataDir != "" {
		if c, err := s.loadConfig(); err == nil && c != nil {
			return c.Root, slices.Clone(c.Previous)
		}
	}
	if s.pushed != nil {
		return s.pushed.Root, slices.Clone(s.pushed.Previous)
	}
	return s.envActive(), nil
}

// nextPreviousRoots is prev after the agent moves from cur to next: cur joins the end, next
// leaves it (it is current again), and the oldest roots not in keep drop out until at most
// dataRootMaxPreviousRoots stay. keep nil means the open items are unknown: nothing is dropped.
func nextPreviousRoots(prev []string, cur, next string, keep map[string]bool) []string {
	out := make([]string, 0, len(prev)+1)
	for _, p := range prev {
		if p != next && p != cur && p != "" {
			out = append(out, p)
		}
	}
	if cur != "" && cur != next {
		out = append(out, cur)
	}
	if keep == nil {
		return out
	}
	for drop := len(out) - dataRootMaxPreviousRoots; drop > 0; drop-- {
		i := slices.IndexFunc(out, func(p string) bool { return !keep[p] })
		if i < 0 {
			break
		}
		out = slices.Delete(out, i, i+1)
	}
	return out
}

// openMoveRoots lists the roots unfinished journal items name; nil when the journal is unreadable,
// so the history keeps everything rather than drop a root a stuck item still needs.
func (s *dataRootState) openMoveRoots() map[string]bool {
	keep := map[string]bool{}
	if s.dataDir == "" {
		return keep
	}
	list, err := s.journalList()
	if err != nil {
		s.warn("data root journal unreadable; keeping every previous root", "error", err)
		return nil
	}
	for _, j := range list.Items {
		if j.Phase != PhaseDone && j.Phase != PhaseRolledBack {
			keep[j.From], keep[j.To] = true, true
		}
	}
	return keep
}

func (s *dataRootState) configPath() string {
	return filepath.Join(s.dataDir, "dataroot", "config.json")
}

// active returns the root new workloads go to: the pushed one, else MCHARBOR_DATA_ROOT
// when it is a clean absolute path outside the deny list, else none.
func (s *dataRootState) active() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pushed != nil {
		return s.pushed.Root
	}
	return s.envActive()
}

func (s *dataRootState) envActive() string {
	if s.envRoot == "" {
		return ""
	}
	cleaned, chk := normaliseDataRootPath(s.envRoot)
	if chk != nil || s.envRootDenied(cleaned) {
		return ""
	}
	return cleaned
}

// envRootDenied applies the deny list to the env root against the host filesystem, so a
// wildcard entry refuses /mnt/tank (ix-applications present) but not /mnt/data; without a
// readable filesystem it falls back to the strict name-only test.
func (s *dataRootState) envRootDenied(p string) bool {
	if s.newFS != nil {
		if fsys, err := s.newFS(s.hostRoot); err == nil {
			return dataRootDeniedOn(fsys, p, s.extraDeny)
		}
	}
	return dataRootDenied(p, s.extraDeny)
}

// hello is the handshake body. The suggestion is only ever reported, never applied: the
// host stores it and the operator adopts it through a validated PUT.
func (s *dataRootState) hello(detect func() (suggested, platform string)) Hello {
	h := Hello{Active: s.active(), InstallKind: s.installKind}
	if env := s.envActive(); env != "" {
		h.Suggested, h.Platform = env, dataRootPlatformAgentEnv
		return h
	}
	if detect != nil {
		h.Suggested, h.Platform = detect()
	}
	return h
}

func (s *dataRootState) validateOptions(ctx context.Context) dataRootValidateOptions {
	opts := dataRootValidateOptions{InstallKind: s.installKind, ExtraDeny: s.extraDeny, NoWriteProbe: s.noWriteProbe}
	if s.dockerRoot != nil {
		opts.DockerRoot = s.dockerRoot(ctx)
	}
	return opts
}

// handle runs one op with no progress frames; the one-shot CLI and tests use it.
func (s *dataRootState) handle(ctx context.Context, op string, body []byte) ([]byte, *dataRootOpError) {
	return s.handleOp(ctx, op, body, nil)
}

// decodeBody unmarshals an op body, refusing a malformed one with invalid_path.
func decodeBody[T any](body []byte) (T, error) {
	var b T
	if err := json.Unmarshal(body, &b); err != nil {
		return b, &dataRootOpError{Code: dataRootCodeInvalidPath, Msg: "bad body"}
	}
	return b, nil
}

// handleOp runs one op and returns its JSON body or a refusal; copy, verify and delete report
// progress through progress, which may be nil.
func (s *dataRootState) handleOp(ctx context.Context, op string, body []byte, progress func(Progress)) ([]byte, *dataRootOpError) {
	out, err := s.dispatch(ctx, op, body, progress)
	if ctx.Err() != nil {
		return nil, &dataRootOpError{Code: dataRootCodeCancelled}
	}
	if err != nil {
		var refusal *dataRootOpError
		if errors.As(err, &refusal) {
			return nil, refusal
		}
		return nil, &dataRootOpError{Code: dataRootCodeFailed, Msg: err.Error()}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, &dataRootOpError{Code: dataRootCodeFailed, Msg: err.Error()}
	}
	return raw, nil
}

func (s *dataRootState) dispatch(ctx context.Context, op string, body []byte, progress func(Progress)) (any, error) {
	switch op {
	case OpValidate:
		b, err := decodeBody[ValidateBody](body)
		if err != nil {
			return nil, err
		}
		return s.validate(ctx, b.Path)
	case OpConfig:
		b, err := decodeBody[ConfigBody](body)
		if err != nil {
			return nil, err
		}
		return s.config(ctx, b)
	case OpMkdir:
		b, err := decodeBody[MkdirBody](body)
		if err != nil {
			return nil, err
		}
		return s.mkdir(b)
	case OpPlan:
		b, err := decodeBody[PlanBody](body)
		if err != nil {
			return nil, err
		}
		return s.plan(ctx, b)
	case OpCopy:
		b, err := decodeBody[CopyBody](body)
		if err != nil {
			return nil, err
		}
		return s.moveCopy(ctx, b, progress)
	case OpVerify:
		b, err := decodeBody[MoveRef](body)
		if err != nil {
			return nil, err
		}
		return s.moveVerify(ctx, b, progress)
	case OpSeal, OpSwitched, OpRollback:
		b, err := decodeBody[MoveRef](body)
		if err != nil {
			return nil, err
		}
		switch op {
		case OpSeal:
			err = s.moveSeal(ctx, b)
		case OpSwitched:
			err = s.moveSwitched(ctx, b)
		default:
			err = s.moveRollback(ctx, b)
		}
		return struct{}{}, err
	case OpDelete:
		b, err := decodeBody[DeleteBody](body)
		if err != nil {
			return nil, err
		}
		return s.moveDelete(ctx, b, progress)
	case OpJournal:
		if err := s.needJournal(); err != nil {
			return nil, err
		}
		return s.journalList()
	case OpBrowse:
		b, err := decodeBody[BrowseBody](body)
		if err != nil {
			return nil, err
		}
		return s.browse(ctx, b.Path)
	}
	return nil, &dataRootOpError{Code: dataRootCodeUnsupported, Msg: "op " + op}
}

// warn logs when the state has a logger; the one-shot CLI runs without one.
func (s *dataRootState) warn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func (s *dataRootState) validate(ctx context.Context, p string) (ValidateResult, error) {
	fsys, err := s.newFS(s.hostRoot)
	if err != nil {
		return ValidateResult{}, err
	}
	return validateDataRoot(fsys, s.validateOptions(ctx), p), nil
}

// config validates the pushed root again before applying it: the host checked it, but the
// agent is the last line between a stored path and the compose project directory.
func (s *dataRootState) config(ctx context.Context, b ConfigBody) (ConfigResult, error) {
	next := dataRootConfig{GraceHours: b.GraceHours}
	if strings.TrimSpace(b.Root) != "" {
		res, err := s.validate(ctx, b.Root)
		if err != nil {
			return ConfigResult{}, err
		}
		if !res.OK {
			return ConfigResult{}, &dataRootOpError{Code: res.Errors[0].Code, Msg: res.Errors[0].Detail}
		}
		next.Root = res.Resolved
	}
	cur, prev := s.moveRootsConfig()
	next.Previous = nextPreviousRoots(prev, cur, next.Root, s.openMoveRoots())
	raw, err := json.Marshal(next)
	if err != nil {
		return ConfigResult{}, err
	}
	if err := writeFileDurable(s.configPath(), raw); err != nil {
		return ConfigResult{}, err
	}
	s.mu.Lock()
	s.pushed = &next
	s.mu.Unlock()
	return ConfigResult{Active: next.Root != "", Resolved: next.Root}, nil
}

// mkdir creates one folder directly beneath the active root or a folder inside it, never
// anywhere else, so the host cannot use it to create paths at will.
func (s *dataRootState) mkdir(b MkdirBody) (MkdirResult, error) {
	root := s.active()
	if root == "" {
		return MkdirResult{}, &dataRootOpError{Code: dataRootCodeMissing, Msg: "no active data root"}
	}
	base, chk := normaliseDataRootPath(b.Root)
	if chk != nil {
		return MkdirResult{}, &dataRootOpError{Code: chk.Code, Msg: b.Root}
	}
	if base != root && !dataRootUnder(base, root) {
		return MkdirResult{}, &dataRootOpError{Code: dataRootCodeDeniedPath, Msg: base}
	}
	if !dataRootSafeName(b.Rel) {
		return MkdirResult{}, &dataRootOpError{Code: dataRootCodeInvalidPath, Msg: b.Rel}
	}
	fsys, err := s.newFS(s.hostRoot)
	if err != nil {
		return MkdirResult{}, err
	}
	if err := fsys.mkdirBeneath(base, b.Rel); err != nil {
		return MkdirResult{}, err
	}
	return MkdirResult{Path: path.Join(base, b.Rel)}, nil
}

// dataRootSafeName accepts one path component: no separator, not "." or "..", no control
// characters, at most 255 bytes.
func dataRootSafeName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\\") {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] == 0x7f {
			return false
		}
	}
	return true
}

// writeFileDurable writes data through a temp file, fsync, rename and a directory fsync, so
// a crash leaves either the old config or the new one, never a torn file.
func writeFileDurable(p string, data []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			errlog.Close(tmp)
			errlog.Log(os.Remove(tmpName))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, p); err != nil {
		return err
	}
	ok = true
	return syncDir(dir)
}

// dataRootCapabilities lists what this agent serves: config, validate, mkdir and plan, and the
// move ops (copy, verify, seal, switched, delete, rollback, journal), on Linux only.
func dataRootCapabilities(goos string) []string {
	if goos != "linux" {
		return nil
	}
	return []string{CapabilityDataRoot, CapabilityDataRootMove}
}

// dataRootRequests tracks running data_root_request ops by id so a cancel frame under the
// same id can stop one, and the connection's end can wait for all of them.
type dataRootRequests struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
}

func newDataRootRequests() *dataRootRequests {
	return &dataRootRequests{cancels: map[string]context.CancelFunc{}}
}

// start runs one request frame. A cancel op stops the request with that id; any other op
// runs in its own goroutine and is answered exactly once through send, with cancelled when
// it was stopped before it finished. progress, when set, carries 0..n data_root_progress
// bodies before the answer and none after the request was stopped.
func (r *dataRootRequests) start(ctx context.Context, s *dataRootState, id string, p *DataRootPayload,
	send func(id string, p *DataRootPayload), progress func(id string, p *DataRootPayload)) {
	if p.Op == DataRootOpCancel {
		r.mu.Lock()
		if cancel, ok := r.cancels[id]; ok {
			cancel()
		}
		r.mu.Unlock()
		return
	}
	opCtx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	if _, dup := r.cancels[id]; dup {
		r.mu.Unlock()
		cancel()
		send(id, &DataRootPayload{ErrorCode: dataRootCodeFailed, Error: "duplicate request id"})
		return
	}
	r.cancels[id] = cancel
	r.mu.Unlock()
	r.wg.Add(1)
	// goroutine lifecycle: ends when the op returns or opCtx ends; the connection cancels ctx on exit.
	go func() {
		defer r.wg.Done()
		defer func() {
			r.mu.Lock()
			delete(r.cancels, id)
			r.mu.Unlock()
			cancel()
		}()
		done := make(chan *DataRootPayload, 1)
		op, body := p.Op, p.Body
		var onProgress func(Progress)
		if progress != nil {
			onProgress = func(pr Progress) {
				if opCtx.Err() != nil {
					return
				}
				raw, err := json.Marshal(pr)
				if err != nil {
					return
				}
				progress(id, &DataRootPayload{Body: raw})
			}
		}
		// goroutine lifecycle: a filesystem call (statfs on a dead NFS server) cannot be
		// interrupted, so it finishes on its own and its answer is dropped into the buffer.
		go func() {
			out, opErr := s.handleOp(opCtx, op, body, onProgress)
			if opErr != nil {
				done <- &DataRootPayload{ErrorCode: opErr.Code, Error: opErr.Msg}
				return
			}
			done <- &DataRootPayload{Body: out}
		}()
		select {
		case res := <-done:
			send(id, res)
		case <-opCtx.Done():
			send(id, &DataRootPayload{ErrorCode: dataRootCodeCancelled})
		}
	}()
}

func (r *dataRootRequests) running() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cancels)
}

func (r *dataRootRequests) wait() { r.wg.Wait() }

// cancelAll stops every running request; the connection calls it on the way out.
func (r *dataRootRequests) cancelAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cancel := range r.cancels {
		cancel()
	}
}

// dataRootHello is the AuthPayload.DataRootHello body, sent only by agents that serve the
// data_root capability; a marshal failure leaves it out rather than failing the connect.
func (a *Agent) dataRootHello() json.RawMessage {
	if a.dataRoot == nil || len(dataRootCapabilities(runtime.GOOS)) == 0 {
		return nil
	}
	raw, err := json.Marshal(a.dataRoot.hello(dataRootNASDetect))
	if err != nil {
		a.logger.Warn("data root hello not sent", "error", err)
		return nil
	}
	return raw
}
