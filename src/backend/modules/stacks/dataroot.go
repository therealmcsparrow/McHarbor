// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrDataRootNameTaken is the 409 code for a stack name another workload already holds under
// the data root; its translations are registered by the dataroot module that raises the clash.
const ErrDataRootNameTaken i18n.MsgCode = "err.data_root.name_taken"

// SetDataRoot wires the optional data-root resolver; nil, the state of a host built without
// that module, leaves every stack on its legacy directory.
func (s *Service) SetDataRoot(r dr.Resolver) { s.dataRoot = r }

// pinDataDir returns the directory a new stack is pinned to: the one the caller already
// allocated, else <root>/<stack> claimed now, else "" when no root is set for the environment.
// A name another workload owns surfaces as dr.ErrNameTaken before anything is written.
func (s *Service) pinDataDir(ctx context.Context, req CreateRequest, safeName string) (string, error) {
	if req.DataDir != "" {
		return req.DataDir, nil
	}
	if req.EnvironmentID == nil || *req.EnvironmentID == "" {
		return "", nil
	}
	dir, _, err := dr.AllocateIn(ctx, s.dataRoot, *req.EnvironmentID, dr.Allocation{Name: safeName, Kind: "stack", Ref: safeName})
	return dir, err
}

// stackDataDir returns the data_dir pinned on the stack whose compose files live in
// projectPath (the data folder itself for a local pinned stack), or "" for a legacy stack, an
// unknown path or a database that cannot answer.
func (s *Service) stackDataDir(ctx context.Context, projectPath string) string {
	dir, err := s.stackPin(ctx, projectPath)
	if err != nil {
		return ""
	}
	return dir
}

// stackPin is stackDataDir with the lookup error kept, for removal, which must not read an
// unanswered question as "not pinned" and delete a data folder.
func (s *Service) stackPin(ctx context.Context, projectPath string) (string, error) {
	if s.db == nil {
		return "", nil
	}
	var dir string
	err := s.db.QueryRowContext(ctx, "SELECT data_dir FROM stacks WHERE project_path = ?", projectPath).Scan(&dir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return dir, err
}

// composeCommandArgs is the argument list of one local compose run. The compose file and
// .env are the snapshot's, so compose reads exactly what the host-access guard checked;
// --project-directory keeps relative binds, build contexts and env_file in the stack folder.
func composeCommandArgs(projectDir, composeFile, envFile string, args []string) []string {
	out := []string{"compose", "--project-directory", projectDir, "-f", composeFile, "--env-file", envFile}
	return append(out, args...)
}

// maxComposeInputBytes bounds one compose file or .env read into a snapshot, so a container
// that can write the stack folder cannot make McHarbor buffer an arbitrarily large file.
const maxComposeInputBytes = 8 << 20

// errComposeInputLinked refuses a compose file or .env that is not a plain file: reading
// through a link a container planted would hand McHarbor's own files to compose.
var errComposeInputLinked = errors.New("compose input is a link or not a regular file")

// composeSnapshot is one local compose run's input, read once from the stack folder into a
// folder only McHarbor can write. The guard checks it and compose runs from it, so a
// container rewriting the stack folder between the two changes neither.
type composeSnapshot struct {
	dir        string
	projectDir string
	file       string
	content    []byte
	env        []byte
}

// takeComposeSnapshot copies composeFile and .env out of projectPath into a fresh 0700 folder
// under McHarbor's data dir. An absent .env is first created empty in the stack folder and
// an existing one is never rewritten, as before.
func (s *Service) takeComposeSnapshot(projectPath, composeFile string) (*composeSnapshot, error) {
	if _, err := ensureEnvFile(projectPath); err != nil {
		return nil, fmt.Errorf("preparing the stack .env: %w", err)
	}
	src := composeFile
	if !filepath.IsAbs(src) {
		src = filepath.Join(projectPath, src)
	}
	content, err := readComposeInput(src)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", composeFile, err)
	}
	env, err := readComposeInput(filepath.Join(projectPath, ".env"))
	if err != nil {
		return nil, fmt.Errorf("reading the stack .env: %w", err)
	}
	parent := filepath.Join(s.dataDir, "compose-runs")
	if s.dataDir == "" {
		parent = filepath.Join(os.TempDir(), "mcharbor-compose-runs")
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, fmt.Errorf("creating the compose snapshot folder: %w", err)
	}
	dir, err := os.MkdirTemp(parent, "run-*")
	if err != nil {
		return nil, fmt.Errorf("creating the compose snapshot: %w", err)
	}
	snap := &composeSnapshot{dir: dir, projectDir: projectPath, file: filepath.Base(composeFile), content: content, env: env}
	if err := errors.Join(createComposeInput(snap.composePath(), content), createComposeInput(snap.envPath(), env)); err != nil {
		snap.remove()
		return nil, fmt.Errorf("writing the compose snapshot: %w", err)
	}
	return snap, nil
}

func (c *composeSnapshot) composePath() string { return filepath.Join(c.dir, c.file) }

func (c *composeSnapshot) envPath() string { return filepath.Join(c.dir, ".env") }

// args is the compose argument list that runs this snapshot in its stack folder.
func (c *composeSnapshot) args(args []string) []string {
	return composeCommandArgs(c.projectDir, c.composePath(), c.envPath(), args)
}

// remove deletes the snapshot; a failure leaves a private copy behind, never a broken run.
func (c *composeSnapshot) remove() {
	if c == nil {
		return
	}
	if err := os.RemoveAll(c.dir); err != nil {
		slog.Warn("stacks: removing a compose snapshot failed", "path", c.dir, "error", err)
	}
}

// readComposeInput reads a regular file without following a link: the leaf is lstat'ed, and
// the opened file must be that same inode, so a link swapped in between is refused too.
func readComposeInput(p string) ([]byte, error) {
	before, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errComposeInputLinked
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { closeutil.Report(f.Close(), p) }()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, opened) {
		return nil, errComposeInputLinked
	}
	data, err := io.ReadAll(io.LimitReader(f, maxComposeInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxComposeInputBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", filepath.Base(p), maxComposeInputBytes)
	}
	return data, nil
}

// createComposeInput writes a snapshot file; O_EXCL in a folder McHarbor just made means
// nothing else can have put a file or link there first.
func createComposeInput(p string, data []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}

// guardInput is what the host-access guard reads for this snapshot: its compose content and
// exactly the variables compose will interpolate from, the snapshot .env overlaid by the
// child environment. A reference compose sees as unset is resolved here as unset, because
// the guard would otherwise look it up in the live stack folder's .env.
func (c *composeSnapshot) guardInput(childEnv []string) ([]byte, map[string]string) {
	vars := parseDotEnv(c.env)
	for _, entry := range childEnv {
		if k, v, ok := strings.Cut(entry, "="); ok {
			vars[k] = v
		}
	}
	return []byte(resolveUnsetComposeRefs(string(c.content), vars)), vars
}

// parseDotEnv reads KEY=VALUE lines the way the host-access guard reads a stack's .env.
func parseDotEnv(data []byte) map[string]string {
	vars := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		if k, v, ok := strings.Cut(line, "="); ok {
			vars[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return vars
}

var composeRefRe = regexp.MustCompile(`\$\$|\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?+])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// resolveUnsetComposeRefs replaces every reference to a name absent from vars with what
// compose yields for an unset variable, repeating while a default introduces another; each
// replacement shortens the text, so it ends. A ? form becomes empty: compose fails on it.
func resolveUnsetComposeRefs(s string, vars map[string]string) string {
	for {
		next := composeRefRe.ReplaceAllStringFunc(s, func(m string) string {
			if m == "$$" {
				return m
			}
			sub := composeRefRe.FindStringSubmatch(m)
			name, op, arg := sub[1], sub[2], sub[3]
			if name == "" {
				name = sub[4]
			}
			if _, set := vars[name]; set {
				return m
			}
			if op == ":-" || op == "-" {
				return arg
			}
			return ""
		})
		if next == s {
			return s
		}
		s = next
	}
}

// ensureEnvFile returns <dir>/.env, creating it empty when absent so --env-file always names
// a file. O_EXCL never writes through a link a container planted, and an existing file is
// kept: it is what the run's snapshot copies.
func ensureEnvFile(dir string) (string, error) {
	p := filepath.Join(dir, ".env")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return p, nil
	}
	if err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return p, nil
}

// writeStackFile replaces path through a temp file and a rename, so a symlink planted in a
// stack folder a container can write is replaced rather than followed to its target.
func writeStackFile(target string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".mcharbor-write-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(name, mode)); err != nil {
		if rmErr := os.Remove(name); rmErr != nil {
			slog.Warn("stacks: removing a temp file failed", "path", name, "error", rmErr)
		}
		return err
	}
	if err := os.Rename(name, target); err != nil {
		if rmErr := os.Remove(name); rmErr != nil {
			slog.Warn("stacks: removing a temp file failed", "path", name, "error", rmErr)
		}
		return err
	}
	return nil
}

// composeGuardBase is the folder compose resolves relative paths and reads .env in: the
// project path, except for an agent's pinned stack, whose files run in data_dir on its host.
func composeGuardBase(projectPath, dataDir string, agent bool) string {
	if agent && dataDir != "" {
		return dataDir
	}
	return projectPath
}

// remoteEnvFileUnvouched reports a .env beside an agent's pinned folder as seen from
// McHarbor: the agent replaces it before compose runs, so values read from it prove nothing.
func remoteEnvFileUnvouched(base string, remote bool) bool {
	if !remote {
		return false
	}
	_, err := os.Lstat(filepath.Join(base, ".env"))
	return err == nil
}

// isAgentEnv reports whether envID is served by an agent; a service built without a pool, as
// in tests, has only local environments.
func (s *Service) isAgentEnv(ctx context.Context, envID string) bool {
	return envID != "" && s.dockerPool != nil && s.dockerPool.IsAgentEnvContext(ctx, envID)
}

// releaseDataDir frees the data-root name behind dataDir. The allocation is named after the
// folder, which a rename of the stack does not move. Best-effort: a failure leaves a name
// that cannot be claimed again, not lost data.
func (s *Service) releaseDataDir(ctx context.Context, envID, dataDir string) {
	if dataDir == "" {
		return
	}
	name := path.Base(filepath.ToSlash(dataDir))
	if err := dr.ReleaseIn(ctx, s.dataRoot, envID, "stack", name); err != nil {
		slog.Warn("stacks: releasing the data-root name failed", "env", envID, "name", name, "error", err)
	}
}

// removableProjectPath reports whether McHarbor may delete projectPath on removal: never a
// stack folder under the data root, which holds the operator's data, and never when the
// pin could not be read.
func removableProjectPath(projectPath, dataDir string, pinErr error) bool {
	if projectPath == "" || pinErr != nil {
		return false
	}
	return dataDir == "" || !sameStackPath(projectPath, dataDir)
}

// agentComposePayload builds the frame an agent runs compose from; ProjectDirectory is set
// only for a pinned stack, and the project name stays the stack's own folder name.
func agentComposePayload(projectPath, dataDir string, files, env map[string]string, args []string) coreagent.ComposePayload {
	return coreagent.ComposePayload{
		ProjectName:      filepath.Base(projectPath),
		Files:            files,
		Env:              env,
		Args:             args,
		ProjectDirectory: dataDir,
	}
}

// projectDirectoryRefused reports whether a pinned stack must not be sent to this agent: one
// below the data-root floor drops ProjectDirectory and would bind data into its own compose
// directory without a word.
func projectDirectoryRefused(dataDir, version, build string) bool {
	return dataDir != "" && !coreagent.SupportsDataRoot(version, build)
}
