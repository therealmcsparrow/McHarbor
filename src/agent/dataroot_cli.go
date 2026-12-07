// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// dataRootCLIMaxInput bounds the JSON body read from stdin; the largest is a plan of 1000 items.
const dataRootCLIMaxInput = 1 << 20

// dataRootCLIProgressOp marks a progress line on stdout; the last line, the answer, carries no op.
const dataRootCLIProgressOp = "progress"

// dataRootCLIArgs recognises `mcharbor-agent dataroot <op> [flags]`, the one-shot form the
// local environment runs (§ 6.4). A binary invoked as `mcharbor` is the CLI, never this.
func dataRootCLIArgs(argv []string) ([]string, bool) {
	if len(argv) < 2 || argv[1] != "dataroot" {
		return nil, false
	}
	if strings.TrimSuffix(strings.ToLower(filepath.Base(argv[0])), ".exe") == "mcharbor" {
		return nil, false
	}
	return argv[2:], true
}

// runDataRootCLI runs one op on this host and exits with its code.
func runDataRootCLI(args []string) {
	os.Exit(runDataRootCLIWith(args, os.Stdin, os.Stdout, os.Stderr, newDataRootFS))
}

// runDataRootCLIWith reads the op's body as JSON on stdin and writes a DataRootPayload
// ({body} or {errorCode, error}) to stdout. Exit 0 is success, 1 a refusal (the payload
// says which), 2 a usage error with nothing on stdout. With --progress, copy, verify and delete
// first write one {"op":"progress","body":{bytes,entries}} line per frame.
//
// Flags: --host-root maps host paths beneath a directory (the helper container's read-only
// /host); --install-kind native|container selects the bind check; --deny adds a path to the
// deny list (repeatable, for McHarbor's own data dir); --root names the active root mkdir
// may create beneath, and is validated first; --data-dir holds the move journal
// (<dir>/dataroot/journal) and is required by every move op but plan. --verify-bind (repeatable,
// with --bind-origin) checks each bound root against <bind-origin><root> before the op runs.
// --no-write-probe (only with a read-only host view: --host-root other than / or --bind-origin)
// skips the probe writes; probe, one-shot only, then writes into a root --verify-bind proved.
func runDataRootCLIWith(args []string, stdin io.Reader, stdout, stderr io.Writer, newFS func(string) (dataRootFS, error)) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		errlog.Value(fmt.Fprintln(stderr, "usage: mcharbor-agent dataroot <validate|mkdir|plan|browse|probe|copy|verify|seal|switched|delete|rollback|journal> [--host-root DIR] [--install-kind native|container] [--deny PATH]... [--root PATH] [--data-dir DIR] [--bind-origin DIR --verify-bind ROOT...] [--no-write-probe] [--progress] < body.json"))
		return 2
	}
	op := args[0]
	fl := flag.NewFlagSet("dataroot", flag.ContinueOnError)
	fl.SetOutput(stderr)
	hostRoot := fl.String("host-root", "/", "directory the host's / is mounted at")
	installKind := fl.String("install-kind", InstallKindNative, "native or container")
	root := fl.String("root", "", "active data root for mkdir")
	dataDir := fl.String("data-dir", "", "folder holding the move journal")
	withProgress := fl.Bool("progress", false, "write progress lines before the answer")
	noWriteProbe := fl.Bool("no-write-probe", false, "skip the probe writes; the host probes in a writable helper after")
	var deny, verifyBind multiFlag
	fl.Var(&deny, "deny", "extra path to refuse, with everything inside and above it")
	bindOrigin := fl.String("bind-origin", "", "where the helper sees the host's / to check --verify-bind against")
	fl.Var(&verifyBind, "verify-bind", "a bound root that must be the folder <bind-origin><root> names")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	if len(verifyBind) > 0 && !strings.HasPrefix(*bindOrigin, "/") {
		errlog.Value(fmt.Fprintln(stderr, "dataroot: --verify-bind needs an absolute --bind-origin"))
		return 2
	}
	for _, r := range verifyBind {
		if !strings.HasPrefix(r, "/") || path.Clean(r) != r || r == "/" {
			errlog.Value(fmt.Fprintln(stderr, "dataroot: --verify-bind must be a clean absolute path below /"))
			return 2
		}
	}
	if !strings.HasPrefix(*hostRoot, "/") {
		errlog.Value(fmt.Fprintln(stderr, "dataroot: --host-root must be absolute"))
		return 2
	}
	if *noWriteProbe && path.Clean(*hostRoot) == "/" && *bindOrigin == "" {
		errlog.Value(fmt.Fprintln(stderr, "dataroot: --no-write-probe needs a read-only host view (--host-root or --bind-origin)"))
		return 2
	}
	if *installKind != InstallKindNative && *installKind != InstallKindContainer {
		errlog.Value(fmt.Fprintln(stderr, "dataroot: --install-kind must be native or container"))
		return 2
	}

	if *dataDir != "" && !strings.HasPrefix(*dataDir, "/") {
		errlog.Value(fmt.Fprintln(stderr, "dataroot: --data-dir must be absolute"))
		return 2
	}
	s := &dataRootState{installKind: *installKind, hostRoot: *hostRoot, newFS: newFS, newMover: newDataRootMover, dataDir: *dataDir, noWriteProbe: *noWriteProbe}
	if *dataDir != "" {
		deny = append(deny, *dataDir)
	}
	for _, d := range deny {
		if strings.HasPrefix(d, "/") {
			s.extraDeny = append(s.extraDeny, path.Clean(d))
		}
	}
	write := func(p DataRootPayload) int {
		if err := json.NewEncoder(stdout).Encode(p); err != nil {
			errlog.Value(fmt.Fprintln(stderr, "dataroot:", err))
			return 2
		}
		if p.ErrorCode != "" {
			return 1
		}
		return 0
	}
	refuse := func(code, msg string) int { return write(DataRootPayload{ErrorCode: code, Error: msg}) }

	switch op {
	case OpValidate, OpMkdir, OpPlan, OpBrowse:
	case OpProbe:
		if len(verifyBind) == 0 {
			return refuse(dataRootCodeMissing, "probe needs --verify-bind")
		}
	case OpCopy, OpVerify, OpSeal, OpSwitched, OpDelete, OpRollback, OpJournal:
		if *dataDir == "" {
			return refuse(dataRootCodeMissing, op+" needs --data-dir")
		}
	default:
		return refuse(dataRootCodeUnsupported, "op "+op+" is not served by the one-shot runner")
	}
	if len(verifyBind) > 0 {
		if err := verifyBoundRoots(path.Clean(*bindOrigin), verifyBind); err != nil {
			return refuse(dataRootCodeOf(err), err.Error())
		}
	}
	body, err := io.ReadAll(io.LimitReader(stdin, dataRootCLIMaxInput))
	if err != nil {
		return refuse(dataRootCodeFailed, err.Error())
	}
	if !json.Valid(body) {
		return refuse(dataRootCodeInvalidPath, "stdin is not JSON")
	}
	if op == OpProbe {
		res, err := probeRoot(context.Background(), s, body, verifyBind)
		if err != nil {
			return refuse(dataRootCodeOf(err), err.Error())
		}
		raw, err := json.Marshal(res)
		if err != nil {
			return refuse(dataRootCodeFailed, err.Error())
		}
		return write(DataRootPayload{Body: raw})
	}
	if op == OpMkdir {
		if *root == "" {
			return refuse(dataRootCodeMissing, "mkdir needs --root")
		}
		check := s
		if *bindOrigin != "" {
			// A helper binds the root at its own path: create there, and check the host view the root
			// was verified against (read-only, so its write probe is left to the earlier validation).
			if path.Clean(*hostRoot) != "/" || !slices.Contains(verifyBind, *root) {
				return refuse(dataRootCodeMissing, "mkdir with --bind-origin needs --host-root / and --verify-bind "+*root)
			}
			check = &dataRootState{installKind: s.installKind, hostRoot: path.Clean(*bindOrigin), newFS: newFS, extraDeny: s.extraDeny, noWriteProbe: true}
		}
		res, err := check.validate(context.Background(), *root)
		if err != nil {
			return refuse(dataRootCodeOf(err), err.Error())
		}
		if !res.OK {
			return refuse(res.Errors[0].Code, res.Errors[0].Detail)
		}
		s.pushed = &dataRootConfig{Root: res.Resolved}
	}
	var progress func(Progress)
	if *withProgress {
		progress = func(pr Progress) {
			raw, err := json.Marshal(pr)
			if err == nil {
				err = json.NewEncoder(stdout).Encode(DataRootPayload{Op: dataRootCLIProgressOp, Body: raw})
			}
			if err != nil {
				errlog.Value(fmt.Fprintln(stderr, "dataroot: progress:", err))
			}
		}
	}
	out, opErr := s.handleOp(context.Background(), op, body, progress)
	if opErr != nil {
		return refuse(opErr.Code, opErr.Msg)
	}
	return write(DataRootPayload{Body: out})
}

// multiFlag collects a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
