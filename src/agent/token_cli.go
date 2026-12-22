// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// sealCommandUsage is printed for `token help` and for a usage error.
const sealCommandUsage = `usage: mcharbor-agent token <command> [--data-dir DIR]

  seal [--stdin]   seal the agent token into DIR/token.sealed. With --stdin the token is read
                   from standard input; otherwise it is taken from MCHARBOR_AGENT_TOKEN_FILE,
                   the mcharbor_agent_token secret or credential, or MCHARBOR_AGENT_TOKEN.
  status           show where the token would come from at start, and the seal's state.
  forget --yes     remove the seal and its salt.
  help             show this text.

DIR defaults to MCHARBOR_DATA_DIR, else /var/lib/mcharbor-agent. The token is never printed;
status shows a fingerprint (the first 12 hex digits of its SHA-256).
`

// tokenCLITimeout bounds one token command, systemd-creds included.
const tokenCLITimeout = 30 * time.Second

// tokenCLIArgs recognises `mcharbor-agent token <command>`. A binary invoked as mcharbor is the
// CLI, never this.
func tokenCLIArgs(argv []string) ([]string, bool) {
	if len(argv) < 2 || argv[1] != "token" {
		return nil, false
	}
	if strings.TrimSuffix(strings.ToLower(filepath.Base(argv[0])), ".exe") == "mcharbor" {
		return nil, false
	}
	return argv[2:], true
}

// runTokenCLI runs one token command and exits with its code.
func runTokenCLI(args []string) {
	ctx, cancel := context.WithTimeout(context.Background(), tokenCLITimeout)
	code := runTokenCLIWith(ctx, args, newTokenHost(), os.Stdin, os.Stdout, os.Stderr)
	cancel()
	os.Exit(code)
}

// runTokenCLIWith is runTokenCLI with its host and streams supplied. Exit 0 is success, 1 a
// failure (or, for status, no usable token), 2 a usage error.
func runTokenCLIWith(ctx context.Context, args []string, h tokenHost, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		errlog.Value(fmt.Fprint(stderr, sealCommandUsage))
		return 2
	}
	cmd := args[0]
	fset := flag.NewFlagSet("token "+cmd, flag.ContinueOnError)
	fset.SetOutput(stderr)
	defaultDir := strings.TrimSpace(h.getenv("MCHARBOR_DATA_DIR"))
	if defaultDir == "" {
		defaultDir = "/var/lib/mcharbor-agent"
	}
	dataDir := fset.String("data-dir", defaultDir, "the agent's data directory")
	fromStdin := fset.Bool("stdin", false, "read the token to seal from standard input")
	yes := fset.Bool("yes", false, "confirm forget")
	if err := fset.Parse(args[1:]); err != nil {
		return 2
	}
	if fset.NArg() > 0 {
		errlog.Value(fmt.Fprintf(stderr, "token %s: unexpected argument %q\n", cmd, fset.Arg(0)))
		return 2
	}
	switch cmd {
	case "help":
		errlog.Value(fmt.Fprint(stdout, sealCommandUsage))
		return 0
	case "seal":
		return tokenCLISeal(ctx, h, *dataDir, *fromStdin, stdin, stdout, stderr)
	case "status":
		return tokenCLIStatus(ctx, h, *dataDir, stdout)
	case "forget":
		if !*yes {
			errlog.Value(fmt.Fprintln(stderr, "token forget removes the sealed token; the agent then needs another source "+
				"to start. Run it again with --yes to confirm."))
			return 2
		}
		removed, err := forgetAgentToken(*dataDir)
		if err != nil {
			errlog.Value(fmt.Fprintf(stderr, "token forget: %v\n", err))
			return 1
		}
		if removed {
			errlog.Value(fmt.Fprintf(stdout, "removed the token seal from %s\n", *dataDir))
		} else {
			errlog.Value(fmt.Fprintf(stdout, "there was no token seal in %s\n", *dataDir))
		}
		return 0
	default:
		errlog.Value(fmt.Fprintf(stderr, "token: unknown command %q\n\n%s", cmd, sealCommandUsage))
		return 2
	}
}

// tokenCLISeal seals the token from stdin, or from the first configured source other than the
// seal itself. It does not contact McHarbor: a wrong token is found at the next connection.
func tokenCLISeal(ctx context.Context, h tokenHost, dataDir string, fromStdin bool, stdin io.Reader, stdout, stderr io.Writer) int {
	if !h.canSeal {
		errlog.Value(fmt.Fprintf(stderr, "token seal: %v\n", errSealUnsupported))
		return 1
	}
	var tok string
	if fromStdin {
		raw, err := io.ReadAll(io.LimitReader(stdin, tokenMaxLen+2))
		if err != nil {
			errlog.Value(fmt.Fprintf(stderr, "token seal: reading standard input: %v\n", err))
			return 1
		}
		tok = string(raw)
	} else {
		// The seal itself is left out: re-sealing what is already sealed proves nothing.
		res, err := resolveUnsealedToken(h)
		if err != nil {
			errlog.Value(fmt.Fprintf(stderr, "token seal: %v\n", err))
			return 1
		}
		tok = res.Token
		errlog.Value(fmt.Fprintf(stdout, "sealing the token from %s\n", res.Source))
	}
	tok, err := normalizeAgentToken(tok)
	if err != nil {
		errlog.Value(fmt.Fprintf(stderr, "token seal: %v\n", err))
		return 1
	}
	// A different MCHARBOR_AGENT_TOKEN in this shell is recorded as superseded, so it cannot win
	// over the new seal if the same value is also in the agent's unit.
	scheme, err := sealAgentToken(ctx, h, dataDir, tok, h.getenv(agentTokenEnv))
	if err != nil {
		errlog.Value(fmt.Fprintf(stderr, "token seal: %v\n", err))
		return 1
	}
	errlog.Value(fmt.Fprintf(stdout, "sealed %s into %s (scheme %s)\n", tokenFingerprint(tok), filepath.Join(dataDir, tokenSealName), scheme))
	errlog.Value(fmt.Fprintln(stdout, "warning: if the agent's unit (Environment=), compose file or docker run command still sets "+
		"MCHARBOR_AGENT_TOKEN to a token this seal did not replace, that variable overrides the seal at start. Remove it, then restart the agent."))
	return 0
}

// tokenCLIStatus prints the seal's state and the source the agent would use at start, as seen
// from this shell's environment.
func tokenCLIStatus(ctx context.Context, h tokenHost, dataDir string, stdout io.Writer) int {
	out := func(format string, a ...any) { errlog.Value(fmt.Fprintf(stdout, format, a...)) }
	sealPath := filepath.Join(dataDir, tokenSealName)
	out("install:   %s\n", orUnknown(h.installKind))
	out("data dir:  %s\n", dataDir)
	if fi, err := os.Lstat(sealPath); err == nil {
		sealed, info, warnings, openErr := openTokenSeal(ctx, h, dataDir)
		out("seal:      %s (mode %04o, scheme %s, machine-bound %t)\n", sealPath, fi.Mode().Perm(), orUnknown(info.Scheme), info.MachineBound)
		for _, w := range warnings {
			out("warning:   %s\n", w)
		}
		if openErr != nil {
			out("opens:     no: %v\n", openErr)
		} else {
			out("opens:     yes, %s\n", tokenFingerprint(sealed))
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		out("seal:      none\n")
		if h.installKind == InstallKindNative {
			out("note:      a container agent keeps its seal in its own data volume; for one, run " +
				"`docker exec mcharbor-agent mcharbor-agent token status`\n")
		}
	} else {
		out("seal:      %s cannot be checked: %v\n", sealPath, err)
	}
	switch {
	case !h.canSeal:
		out("sealing:   not supported on this platform; use MCHARBOR_AGENT_TOKEN_FILE\n")
	case h.creds != nil:
		out("systemd-creds: usable; new seals use it\n")
	default:
		out("systemd-creds: not usable here; new seals use aes-gcm\n")
	}
	res, err := resolveAgentToken(ctx, h, dataDir)
	if err != nil {
		out("at start:  no usable token: %v\n", err)
		return 1
	}
	out("at start:  %s, %s\n", res.Source, tokenFingerprint(res.Token))
	if strings.TrimSpace(h.getenv(credentialsDirectoryEnv)) == "" {
		out("note:      a systemd credential is only visible inside the service; this shell sees none\n")
	}
	switch {
	case res.Source == tokenSourceEnv && !res.Sealable:
		out("warning:   the token comes from MCHARBOR_AGENT_TOKEN and cannot be sealed here; use MCHARBOR_AGENT_TOKEN_FILE\n")
	case res.Source == tokenSourceEnv:
		out("warning:   the token comes from MCHARBOR_AGENT_TOKEN; it is sealed after the next successful connection, " +
			"or now with `mcharbor-agent token seal`\n")
	case res.FileStale != "":
		out("note:      the %s token is older than the sealed one, which McHarbor rotated; the sealed one is used\n", res.FileStale)
	case res.EnvStale:
		out("warning:   MCHARBOR_AGENT_TOKEN holds a token the seal replaced; remove it from the agent's environment\n")
	case res.EnvSet:
		out("warning:   MCHARBOR_AGENT_TOKEN is set but not used; remove it from the agent's environment\n")
	}
	return 0
}

// orUnknown names an empty value.
func orUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}
