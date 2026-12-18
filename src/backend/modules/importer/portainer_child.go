// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/helpermode"
)

// dbChildName is the hidden helper mode that parses an uploaded Portainer database. A hostile
// bbolt file can fault inside bbolt (a fatal error no recover catches) or loop forever, so the
// file is never opened inside the McHarbor process: a child process of the same binary opens it,
// and the server only ever sees JSON or a failed child.
const dbChildName = helpermode.Prefix + "importer-portainer-db"

// Bounds the parent puts on the child.
const (
	dbChildOutputLimit = 128 << 20
	dbChildStderrLimit = 16 << 10
	dbChildWaitDelay   = 2 * time.Second
	// dbChildAddressSpace caps the child's virtual memory where the OS allows it (Linux): room for
	// a 512 MiB mapping plus the decoded records.
	dbChildAddressSpace = 4 << 30
	// dbChildHeapLimit is the Go runtime's soft heap goal inside the child.
	dbChildHeapLimit = 1 << 30
)

// dbChildTimeout is the hard limit on one child; a test shortens it.
var dbChildTimeout = 20 * time.Second

// dbChildSlots bounds how many database readers run at once; one more upload is told to retry
// (ErrBusy) instead of queueing a process per request.
var dbChildSlots = make(chan struct{}, 2)

// dbChildCommand builds the child process for path: the McHarbor binary in helper mode, with an
// environment that carries nothing of the server's (no keys, no tokens). A test replaces it.
var dbChildCommand = func(ctx context.Context, path string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locating the McHarbor binary: %w", err)
	}
	cmd := exec.CommandContext(ctx, exe, dbChildName, path) //nolint:gosec // the binary is McHarbor itself and path is the importer's own temp file
	cmd.Env = childEnv()
	return cmd, nil
}

// childEnv is the child's whole environment; Windows needs SYSTEMROOT to start a process at all.
func childEnv() []string {
	if runtime.GOOS == "windows" {
		return []string{"SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
	}
	return []string{}
}

func init() {
	if err := helpermode.Register(dbChildName, runDBChild); err != nil {
		panic(err) // panic-ok: a helper name two owners claim must abort start-up with its named error
	}
}

// childResult is the one JSON document the child writes to stdout.
type childResult struct {
	Data   *portainerData `json:"data,omitempty"`
	Error  string         `json:"error,omitempty"`
	Detail string         `json:"detail,omitempty"`
}

// childErrors are the typed failures that cross the process boundary by name.
var childErrors = map[string]error{
	"database_corrupt":    ErrDatabaseCorrupt,
	"wrong_secret_key":    ErrWrongSecretKey,
	"unsupported_version": ErrUnsupportedVersion,
	"too_many_stacks":     ErrTooManyStacks,
	"too_many_entries":    ErrArchiveTooManyEntries,
	"no_database":         ErrNoDatabase,
}

// childErrorName names err for the parent; anything untyped is a corrupt database.
func childErrorName(err error) string {
	for name, typed := range childErrors {
		if errors.Is(err, typed) {
			return name
		}
	}
	return "database_corrupt"
}

// runDBChild is the child's entry: argument one is the database path, stdin carries the
// Portainer secret key (never an argument, never the environment), stdout gets childResult.
func runDBChild(args []string, stdin io.Reader, stdout, _ io.Writer) int {
	// A fault on the mapped file becomes a panic the recover below turns into an answer.
	debug.SetPanicOnFault(true)
	debug.SetMemoryLimit(dbChildHeapLimit)
	limitChildAddressSpace(dbChildAddressSpace)
	if len(args) != 1 {
		return 2
	}
	secret, err := io.ReadAll(io.LimitReader(stdin, maxFormField+1))
	if err != nil || len(secret) > maxFormField {
		return 2
	}
	data, rerr := func() (d *portainerData, e error) {
		defer func() {
			if r := recover(); r != nil {
				d, e = nil, fmt.Errorf("%w: %v", ErrDatabaseCorrupt, r)
			}
		}()
		return readStore(args[0], string(secret))
	}()
	res := childResult{Data: data}
	if rerr != nil {
		res = childResult{Error: childErrorName(rerr), Detail: rerr.Error()} //nolint:gocritic // the child's pipe to its parent, not a client response; the parent wraps it and the handler redacts it through response.*Cause
	}
	if err := json.NewEncoder(stdout).Encode(res); err != nil {
		return 2
	}
	if rerr != nil {
		return 3
	}
	return 0
}

// cappedBuffer keeps at most limit bytes and remembers that more came.
type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

// Write keeps what fits and reports the whole write as taken, so the child is never blocked.
func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); room < len(p) {
		c.over = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return c.buf.Write(p)
}

// readPortainerDB parses the database in a child process under a hard timeout, an output cap
// and, on Linux, its own process group and an address-space limit. A crash, a hang, garbage or
// oversized output all read as ErrDatabaseCorrupt; the server process never opens the file.
func readPortainerDB(ctx context.Context, path, secret string) (*portainerData, error) {
	select {
	case dbChildSlots <- struct{}{}:
		defer func() { <-dbChildSlots }()
	default:
		return nil, ErrBusy
	}
	childCtx, cancel := context.WithTimeout(ctx, dbChildTimeout)
	defer cancel()
	cmd, err := dbChildCommand(childCtx, path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDatabaseCorrupt, err)
	}
	stdout := &cappedBuffer{limit: dbChildOutputLimit}
	cmd.Stdin = strings.NewReader(secret)
	cmd.Stdout = stdout
	cmd.Stderr = &cappedBuffer{limit: dbChildStderrLimit}
	cmd.WaitDelay = dbChildWaitDelay
	isolateChild(cmd)
	runErr := runChild(cmd)
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("%w: %w", ErrScanTimeout, ctx.Err())
	case childCtx.Err() != nil:
		return nil, fmt.Errorf("%w: the reader did not finish in %s", ErrDatabaseCorrupt, dbChildTimeout)
	case stdout.over:
		return nil, fmt.Errorf("%w: the reader's answer is larger than the import takes", ErrDatabaseCorrupt)
	}
	var res childResult
	if err := json.Unmarshal(stdout.buf.Bytes(), &res); err != nil {
		return nil, fmt.Errorf("%w: the reader stopped without an answer", ErrDatabaseCorrupt)
	}
	if res.Error != "" {
		typed, ok := childErrors[res.Error]
		if !ok {
			typed = ErrDatabaseCorrupt
		}
		return nil, fmt.Errorf("%w: %s", typed, res.Detail)
	}
	if runErr != nil || res.Data == nil {
		return nil, fmt.Errorf("%w: the reader failed", ErrDatabaseCorrupt)
	}
	return res.Data, nil
}
