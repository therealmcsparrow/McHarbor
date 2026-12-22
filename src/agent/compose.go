// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gorilla/websocket"
)

var composeProjectNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// runComposeCmd runs a compose command; a test stands in for it to see what compose reads.
var runComposeCmd = (*exec.Cmd).Run

// runCompose runs one compose command and reports it on conn: compose_output frames while it
// runs when the host set Stream, then exactly one compose_result. Every write goes through
// writeMu so a deploy cannot starve stats or exec.
func (a *Agent) runCompose(ctx context.Context, conn *websocket.Conn, id string, payload ComposePayload) {
	send := func(msg WSMessage) {
		writeMu.Lock()
		err := conn.WriteJSON(msg)
		writeMu.Unlock()
		if err != nil {
			a.logger.Warn("compose frame write failed", "id", id, "type", msg.Type, "project", payload.ProjectName, "error", err)
		}
	}
	var emit func(string)
	if payload.Stream {
		emit = func(chunk string) {
			send(WSMessage{Type: MsgComposeOutput, ID: id, Compose: &ComposePayload{Output: chunk}})
		}
	}
	result := a.executeCompose(ctx, payload, emit)
	send(WSMessage{Type: MsgComposeResult, ID: id, Compose: result})
}

// executeCompose does the whole run and never returns nil. emit, when set, receives paced
// output while compose runs; the result still carries the whole output.
func (a *Agent) executeCompose(ctx context.Context, payload ComposePayload, emit func(string)) *ComposePayload {
	projectName := strings.TrimSpace(payload.ProjectName)
	if !composeProjectNameRe.MatchString(projectName) {
		return &ComposePayload{Success: false, Error: "invalid compose project name"}
	}
	if len(payload.Args) == 0 {
		return &ComposePayload{Success: false, Error: "missing compose command arguments"}
	}
	if len(payload.Files) == 0 {
		return &ComposePayload{Success: false, Error: "missing compose project files"}
	}

	// A pinned stack's whole folder lives in its data directory: build context, env_file,
	// extends files and ./x binds all resolve there. Any other stack keeps its ComposeDir folder.
	projectDir := filepath.Join(a.cfg.ComposeDir, projectName)
	if pinned := strings.TrimSpace(payload.ProjectDirectory); pinned != "" {
		dir, err := composeProjectDirectory(a.dataRoot, pinned)
		if err != nil {
			return &ComposePayload{Success: false, Error: fmt.Sprintf("refusing compose project directory %s: %v", pinned, err)}
		}
		projectDir = filepath.FromSlash(dir)
	} else if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return &ComposePayload{Success: false, Error: fmt.Sprintf("creating compose project directory: %v", err)}
	}

	if err := writeComposeProjectFiles(projectDir, payload.Files); err != nil {
		return &ComposePayload{Success: false, Error: err.Error()}
	}
	// Compose reads the host's files from a folder only the agent can write, not from the stack
	// folder a container may rewrite after they were written; the snapshot also keeps a .env
	// that may hold an older backend's resolved credentials off the stack folder entirely.
	snapshot, err := writeComposeSnapshot(a.cfg.DataDir, payload.Files)
	if err != nil {
		return &ComposePayload{Success: false, Error: err.Error()}
	}
	defer func() {
		if err := os.RemoveAll(snapshot); err != nil {
			a.logger.Warn("removing compose snapshot failed", "path", snapshot, "error", err)
		}
	}()

	cmd := exec.CommandContext(ctx, "docker", composeArgs(projectName, projectDir, snapshot, payload.Args)...)
	cmd.Dir = projectDir
	cmd.Env = composeCommandEnv(scrubAgentSecrets(os.Environ()), payload.Env, a.cfg.DockerHost)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	isolateCompose(cmd, composeCancelGrace)
	if emit != nil {
		out := newBuildxOutput(emit, buildxFrameBytes, buildxFrameInterval, buildxOutputBacklog)
		cmd.Stdout = io.MultiWriter(&stdout, out)
		cmd.Stderr = io.MultiWriter(&stderr, out)
		// Close drains the paced backlog, so every frame is on the wire before the result.
		defer out.Close()
	}

	if err := runComposeCmd(cmd); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText == "" {
			errText = err.Error()
		}
		if ctx.Err() != nil {
			errText = "compose was cancelled: " + errText
		}
		return &ComposePayload{
			Success: false,
			Output:  strings.TrimSpace(stdout.String()),
			Error:   errText,
		}
	}

	return &ComposePayload{
		Success: true,
		Output:  strings.TrimSpace(combineComposeOutput(stdout.String(), stderr.String())),
	}
}

// composeArgs builds the docker compose command line. The compose file and .env are the
// run's snapshot, so compose reads exactly what the host sent; --project-directory keeps
// relative binds, build contexts, env_file and extends files resolving in the stack folder.
func composeArgs(projectName, projectDir, snapshot string, args []string) []string {
	out := []string{
		"compose", "--project-name", projectName, "--project-directory", projectDir,
		"-f", filepath.Join(snapshot, "docker-compose.yml"), "--env-file", filepath.Join(snapshot, ".env"),
	}
	return append(out, args...)
}

// writeComposeProjectFiles writes the host's compose files into dir so the stack folder shows
// what runs. The .env never goes there: compose reads it from the snapshot, and an operator's
// own .env in the folder is left alone. Every file is replaced through a rename, so a link
// planted in the folder is never followed.
func writeComposeProjectFiles(dir string, files map[string]string) error {
	for name := range files {
		if !isSafeComposeFileName(name) {
			return fmt.Errorf("unsafe compose project file name: %s", name)
		}
	}
	for name, content := range files {
		if name == ".env" {
			continue
		}
		if err := replaceComposeFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return fmt.Errorf("writing compose project file %s: %w", name, err)
		}
	}
	return nil
}

// writeComposeSnapshot writes the host's files, and an empty .env when none was sent, into a
// fresh 0700 folder under the agent's data dir and returns it. O_EXCL in a folder the agent
// just made means no file or link can be there first.
func writeComposeSnapshot(dataDir string, files map[string]string) (string, error) {
	if dataDir == "" {
		dataDir = defaultAgentDataDir
	}
	parent := filepath.Join(dataDir, "compose-runs")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", fmt.Errorf("creating compose snapshot folder: %w", err)
	}
	dir, err := os.MkdirTemp(parent, "run-*")
	if err != nil {
		return "", fmt.Errorf("creating compose snapshot: %w", err)
	}
	write := func(name, content string) error {
		if !isSafeComposeFileName(name) {
			return fmt.Errorf("unsafe compose project file name: %s", name)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, werr := f.WriteString(content)
		return errors.Join(werr, f.Close())
	}
	var errs []error
	for name, content := range files {
		errs = append(errs, write(name, content))
	}
	if _, ok := files[".env"]; !ok {
		errs = append(errs, write(".env", ""))
	}
	if err := errors.Join(errs...); err != nil {
		return "", errors.Join(fmt.Errorf("writing compose snapshot: %w", err), os.RemoveAll(dir))
	}
	return dir, nil
}

// replaceComposeFile writes target through a temp file in the same folder and a rename, which
// replaces a symlink rather than writing to its target, and sets mode on a fresh inode.
func replaceComposeFile(target string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".mcharbor-write-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	err = errors.Join(werr, cerr, os.Chmod(name, mode))
	if err == nil {
		err = os.Rename(name, target)
	}
	if err != nil {
		if rmErr := os.Remove(name); rmErr != nil && !os.IsNotExist(rmErr) {
			err = errors.Join(err, rmErr)
		}
		return err
	}
	return nil
}

// composeProjectDirectory admits a pinned stack folder on the checks a data root passes: clean
// and absolute, outside the deny list and the agent's own folders, not containing the active
// root, and with no symlink on the way. It need not be under the current root, so a stack
// keeps deploying after the root changes; a missing folder directly beneath the root is made.
func composeProjectDirectory(s *dataRootState, dir string) (string, error) {
	if s == nil {
		return "", &dataRootOpError{Code: dataRootCodeUnsupported}
	}
	cleaned, chk := normaliseDataRootPath(dir)
	if chk != nil {
		return "", &dataRootOpError{Code: chk.Code, Msg: dir}
	}
	if dataRootDenied(cleaned, s.extraDeny) {
		return "", &dataRootOpError{Code: dataRootCodeDeniedPath, Msg: cleaned}
	}
	root := s.active()
	if root != "" && (cleaned == root || dataRootUnder(root, cleaned)) {
		return "", &dataRootOpError{Code: dataRootCodeDeniedPath, Msg: "contains the data root"}
	}
	fsys, err := s.newFS(s.hostRoot)
	if err != nil {
		return "", err
	}
	resolved, err := resolveDataRootPath(fsys, cleaned)
	if dataRootCodeOf(err) == dataRootCodeMissing && root != "" && path.Dir(cleaned) == root {
		if err := fsys.mkdirBeneath(root, path.Base(cleaned)); err != nil {
			return "", err
		}
		resolved, err = resolveDataRootPath(fsys, cleaned)
	}
	if err != nil {
		return "", err
	}
	if resolved != cleaned {
		return "", &dataRootOpError{Code: dataRootCodeSymlinkInPath, Msg: cleaned + " resolves to " + resolved}
	}
	if info, err := fsys.lstat(resolved); err != nil || !info.Dir {
		return "", &dataRootOpError{Code: dataRootCodeNotDirectory, Msg: resolved}
	}
	return cleaned, nil
}

func isSafeComposeFileName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) {
		return false
	}
	switch name {
	case "docker-compose.yml", "compose.yml", ".env":
		return true
	default:
		return strings.HasPrefix(name, "docker-compose.") && strings.HasSuffix(name, ".yml")
	}
}

func composeCommandEnv(base []string, envVars map[string]string, dockerHost string) []string {
	merged := make([]string, 0, len(base)+len(envVars)+1)
	for _, entry := range base {
		if strings.HasPrefix(entry, "DOCKER_HOST=") {
			continue
		}
		merged = append(merged, entry)
	}
	if strings.TrimSpace(dockerHost) != "" {
		merged = append(merged, "DOCKER_HOST="+dockerHost)
	}
	for key, value := range envVars {
		merged = append(merged, key+"="+value)
	}
	return merged
}

func combineComposeOutput(stdout, stderr string) string {
	stdout = strings.TrimSpace(stdout)
	stderr = strings.TrimSpace(stderr)
	if stdout == "" {
		return stderr
	}
	if stderr == "" {
		return stdout
	}
	return stdout + "\n" + stderr
}
