// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// ImageConfig is the part of an OCI image config that decides how a container runs.
type ImageConfig struct {
	Entrypoint []string
	Cmd        []string
	Env        []string
	WorkingDir string
	User       string
}

// RootProbe is what the planner needs to know about the unpacked tree. The caller
// fills it by reading through the rootfs guard, never by joining paths itself.
type RootProbe struct {
	// SystemdPath is the systemd binary's path inside the rootfs, or "" when there is none.
	SystemdPath string
	// HasSbinInit reports whether /sbin/init exists, which is what the agent runs for systemd.
	HasSbinInit bool
	// HasShell reports whether /bin/sh exists, which the wrapper script needs.
	HasShell bool
	// Passwd and Group are the contents of /etc/passwd and /etc/group, "" when absent.
	Passwd string
	Group  string
}

// File is one thing the plan writes into the rootfs; Target is set for a symlink.
type File struct {
	Path    string
	Content string
	Mode    uint32
	Target  string
}

// Init systems the plan may choose, spelled as the agent's lxc package spells them.
const (
	InitSystemd = "systemd"
	InitNone    = "none"
)

// WrapperPath is where the generated launcher lives. A fixed top-level path that
// the writer creates fresh, so an image cannot pre-place a symlink there.
const WrapperPath = "/.mcharbor/oci-run"

// unitPath is the systemd unit that runs the wrapper beside a booted systemd.
const unitPath = "/etc/systemd/system/mcharbor-oci.service"

// unitLink enables the unit; the link is relative so it resolves inside the rootfs.
const unitLink = "/etc/systemd/system/multi-user.target.wants/mcharbor-oci.service"

// InitPlan is how the container boots and what to write into its rootfs to do it.
type InitPlan struct {
	InitSystem string
	// InitArgv is empty for systemd booted through /sbin/init.
	InitArgv []string
	Files    []File
	// Command is the resolved entrypoint plus cmd, for the record.
	Command  []string
	Warnings []string
}

// ErrNoCommand means the image declares nothing to run and offers no init to boot.
var ErrNoCommand = errors.New("ocirootfs: the image declares no entrypoint or command and has no init to boot")

var envKeyRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var shellNames = map[string]bool{"sh": true, "bash": true, "ash": true, "dash": true, "zsh": true}

// PlanInit maps an image's entrypoint, cmd, env, working directory and user onto an
// init the container can boot.
//
// An image that ships systemd and whose command is empty or just a shell boots
// systemd, so a distribution image behaves like a system container. One that ships
// systemd and a real service command gets a unit that runs it. Everything else runs
// the command directly as PID 1 through a small launcher, because that is what the
// image was built to do.
func PlanInit(cfg ImageConfig, probe RootProbe) (InitPlan, error) {
	command := append(append([]string{}, cfg.Entrypoint...), cfg.Cmd...)
	plan := InitPlan{Command: command}
	hasSystemd := probe.SystemdPath != ""

	shellOnly := len(command) == 1 && shellNames[path.Base(command[0])]
	if hasSystemd && (len(command) == 0 || shellOnly) {
		plan.InitSystem = InitSystemd
		if !probe.HasSbinInit {
			plan.InitArgv = []string{probe.SystemdPath}
		}
		return plan, nil
	}

	if len(command) == 0 {
		if !probe.HasShell {
			return InitPlan{}, ErrNoCommand
		}
		command = []string{"/bin/sh"}
		plan.Command = command
	}
	for _, arg := range command {
		if strings.ContainsRune(arg, 0) {
			return InitPlan{}, fmt.Errorf("ocirootfs: a command argument holds a NUL byte")
		}
	}

	uid, gid, err := ResolveUser(cfg.User, probe.Passwd, probe.Group)
	if err != nil {
		return InitPlan{}, err
	}
	workdir := cfg.WorkingDir

	if !probe.HasShell {
		if !path.IsAbs(command[0]) {
			return InitPlan{}, fmt.Errorf("ocirootfs: %q is not an absolute path and the image has no shell to look it up", command[0])
		}
		if len(cfg.Env) > 0 || (workdir != "" && workdir != "/") || uid != 0 || gid != 0 {
			plan.Warnings = append(plan.Warnings,
				"the image has no /bin/sh, so its environment, working directory and user cannot be applied; the command runs as root in /")
		}
		plan.InitSystem = InitNone
		plan.InitArgv = command
		return plan, nil
	}

	script, warnings := wrapperScript(cfg.Env, workdir, uid, gid, command)
	plan.Warnings = append(plan.Warnings, warnings...)
	plan.Files = append(plan.Files, File{Path: WrapperPath, Content: script, Mode: 0o755})

	if hasSystemd {
		plan.InitSystem = InitSystemd
		if !probe.HasSbinInit {
			plan.InitArgv = []string{probe.SystemdPath}
		}
		plan.Files = append(plan.Files,
			File{Path: unitPath, Content: unitText(), Mode: 0o644},
			File{Path: unitLink, Target: "../mcharbor-oci.service"})
		return plan, nil
	}
	plan.InitSystem = InitNone
	plan.InitArgv = []string{WrapperPath}
	return plan, nil
}

func unitText() string {
	return "[Unit]\nDescription=Image entrypoint\nAfter=network.target\n\n" +
		"[Service]\nType=simple\nExecStart=" + WrapperPath + "\nRestart=on-failure\n\n" +
		"[Install]\nWantedBy=multi-user.target\n"
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func wrapperScript(env []string, workdir string, uid, gid int, command []string) (string, []string) {
	var b strings.Builder
	var warnings []string
	b.WriteString("#!/bin/sh\n")
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || !envKeyRE.MatchString(key) {
			warnings = append(warnings, fmt.Sprintf("the image environment entry %q is not a valid variable and was skipped", key))
			continue
		}
		b.WriteString("export " + key + "=" + shellQuote(value) + "\n")
	}
	if workdir != "" && workdir != "/" {
		b.WriteString("cd " + shellQuote(workdir) + " || exit 126\n")
	}
	quoted := make([]string, len(command))
	for index, arg := range command {
		quoted[index] = shellQuote(arg)
	}
	b.WriteString("set -- " + strings.Join(quoted, " ") + "\n")
	if uid != 0 || gid != 0 {
		b.WriteString("if command -v setpriv >/dev/null 2>&1; then\n")
		fmt.Fprintf(&b, "  exec setpriv --reuid=%d --regid=%d --clear-groups \"$@\"\n", uid, gid)
		b.WriteString("fi\n")
		writeSuFallback(&b, uid, gid, quoted)
		fmt.Fprintf(&b, "echo 'this image runs as uid %d, which needs setpriv or su with a matching /etc/passwd entry, and the rootfs has neither' >&2\nexit 126\n", uid)
		return b.String(), warnings
	}
	b.WriteString("exec \"$@\"\n")
	return b.String(), warnings
}

// writeSuFallback emits the launcher branch for a rootfs with su but no setpriv. su
// takes a name, so the user is looked up by uid and gid in the rootfs's own passwd at
// run time; a user whose primary gid differs from the image's falls through to the error.
func writeSuFallback(b *strings.Builder, uid, gid int, quoted []string) {
	b.WriteString("if command -v su >/dev/null 2>&1; then\n")
	b.WriteString("  name=\n  while IFS=: read -r n _ u g _; do\n")
	fmt.Fprintf(b, "    if [ \"$u\" = %d ] && [ \"$g\" = %d ]; then name=$n; break; fi\n", uid, gid)
	b.WriteString("  done < /etc/passwd\n")
	b.WriteString("  if [ -n \"$name\" ]; then\n")
	b.WriteString("    exec su -s /bin/sh \"$name\" -c " + shellQuote("exec "+strings.Join(quoted, " ")) + "\n")
	b.WriteString("  fi\nfi\n")
}

// ResolveUser resolves an image's USER into numeric ids against the rootfs's own
// passwd and group files, the way a container runtime does. An empty user is root.
// A numeric uid with no passwd entry gets gid 0.
func ResolveUser(user, passwd, group string) (int, int, error) {
	if user == "" {
		return 0, 0, nil
	}
	userPart, groupPart, hasGroup := strings.Cut(user, ":")
	if userPart == "" {
		return 0, 0, fmt.Errorf("ocirootfs: the image user %q has no user part", user)
	}

	var uid, gid int
	if number, err := strconv.Atoi(userPart); err == nil {
		uid = number
		if entry, ok := lookupPasswdByUID(passwd, number); ok {
			gid = entry.gid
		}
	} else if entry, ok := lookupPasswdByName(passwd, userPart); ok {
		uid, gid = entry.uid, entry.gid
	} else {
		return 0, 0, fmt.Errorf("ocirootfs: the image user %q is not in the rootfs's /etc/passwd", userPart)
	}
	if uid < 0 || uid > 1<<31-1 {
		return 0, 0, fmt.Errorf("ocirootfs: the image user id %d is out of range", uid)
	}

	if hasGroup {
		if groupPart == "" {
			return 0, 0, fmt.Errorf("ocirootfs: the image user %q has an empty group", user)
		}
		if number, err := strconv.Atoi(groupPart); err == nil {
			gid = number
		} else if resolved, ok := lookupGroupByName(group, groupPart); ok {
			gid = resolved
		} else {
			return 0, 0, fmt.Errorf("ocirootfs: the image group %q is not in the rootfs's /etc/group", groupPart)
		}
	}
	if gid < 0 || gid > 1<<31-1 {
		return 0, 0, fmt.Errorf("ocirootfs: the image group id %d is out of range", gid)
	}
	return uid, gid, nil
}

type passwdEntry struct{ uid, gid int }

func lookupPasswdByName(passwd, name string) (passwdEntry, bool) {
	return scanPasswd(passwd, func(fields []string) bool { return fields[0] == name })
}

func lookupPasswdByUID(passwd string, uid int) (passwdEntry, bool) {
	return scanPasswd(passwd, func(fields []string) bool { return fields[2] == strconv.Itoa(uid) })
}

func scanPasswd(passwd string, match func([]string) bool) (passwdEntry, bool) {
	for _, line := range strings.Split(passwd, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 4 || !match(fields) {
			continue
		}
		uid, uidErr := strconv.Atoi(fields[2])
		gid, gidErr := strconv.Atoi(fields[3])
		if uidErr != nil || gidErr != nil {
			continue
		}
		return passwdEntry{uid: uid, gid: gid}, true
	}
	return passwdEntry{}, false
}

func lookupGroupByName(group, name string) (int, bool) {
	for _, line := range strings.Split(group, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 3 || fields[0] != name {
			continue
		}
		if gid, err := strconv.Atoi(fields[2]); err == nil {
			return gid, true
		}
	}
	return 0, false
}
