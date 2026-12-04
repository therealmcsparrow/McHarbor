// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/therealmcsparrow/mcharbor-agent/compute/lxc"
	"github.com/therealmcsparrow/mcharbor-agent/compute/ocirootfs"
)

// errOCIConflict is the refusal for a create that names an OCI image beside another
// rootfs source, which would otherwise be silently overwritten.
var errOCIConflict = errors.New("compute: ct_create names an OCI image and also an image id or a template")

// systemdPaths are where a distribution puts the systemd binary.
var systemdPaths = []string{"/lib/systemd/systemd", "/usr/lib/systemd/systemd"}

// passwdLimit bounds how much of /etc/passwd and /etc/group the planner reads.
const passwdLimit = 1 << 20

// populateOCIRootfs pulls the image a create names, lays its layers down in the
// container's rootfs and chooses the init that runs its entrypoint. It writes the
// chosen init into spec, so the state libcontainer is given matches what the plugin
// will send on every start. The registry credential never reaches a log line.
func (rt *computeRuntime) populateOCIRootfs(ctx context.Context, req *CTPayload, spec *lxc.Spec) (*CTOCIResult, error) {
	if req.ImageID != "" || req.Spec.TemplatePath != "" {
		return nil, errOCIConflict
	}
	ref, err := ocirootfs.ParseRef(req.OCI.Image)
	if err != nil {
		return nil, err
	}
	// The confinement a delete gets: whatever a create writes lands inside the pool.
	if err := lxc.CheckRootfsRemovable(req.Spec.RootfsPath, req.Spec.PoolTarget); err != nil {
		return nil, err
	}

	var image *ocirootfs.Image
	var plan ocirootfs.InitPlan
	err = lxc.UnpackOCI(ctx, req.Spec.RootfsPath, lxc.ShiftFor(*spec),
		func(ctx context.Context, scratch string) ([]string, error) {
			client := ocirootfs.NewClient(
				ocirootfs.Platform{OS: "linux", Architecture: runtime.GOARCH},
				req.OCI.Username, req.OCI.Password)
			pulled, err := client.Pull(ctx, ref, scratch)
			if err != nil {
				return nil, fmt.Errorf("compute: pulling %s: %w", ref, err)
			}
			image = pulled
			return pulled.Layers, nil
		},
		func(tree *lxc.RootTree) error {
			var err error
			plan, err = planOCIInit(tree, image.Config)
			if err != nil {
				return err
			}
			return writePlanFiles(tree, plan)
		})
	if err != nil {
		return nil, err
	}

	spec.InitSystem = plan.InitSystem
	spec.InitArgv = plan.InitArgv
	for _, warning := range plan.Warnings {
		rt.logger.Warn("compute: an OCI image could not be mapped exactly",
			"container", req.ContainerID, "image", ref.String(), "warning", warning)
	}
	rt.logger.Info("compute: container rootfs built from an OCI image",
		"container", req.ContainerID, "image", ref.String(), "init", plan.InitSystem)
	return &CTOCIResult{
		Image: ref.String(), Digest: image.ManifestHash,
		InitSystem: plan.InitSystem, InitArgv: plan.InitArgv,
		Command: plan.Command, Warnings: plan.Warnings,
	}, nil
}

// planOCIInit probes the unpacked tree and maps the image config onto an init.
func planOCIInit(tree *lxc.RootTree, cfg ocirootfs.ImageConfig) (ocirootfs.InitPlan, error) {
	probe := ocirootfs.RootProbe{
		HasSbinInit: tree.Exists("/sbin/init"),
		HasShell:    tree.Exists("/bin/sh"),
	}
	for _, candidate := range systemdPaths {
		if tree.Exists(candidate) {
			probe.SystemdPath = candidate
			break
		}
	}
	var err error
	if probe.Passwd, err = tree.ReadFile("/etc/passwd", passwdLimit); err != nil {
		return ocirootfs.InitPlan{}, err
	}
	if probe.Group, err = tree.ReadFile("/etc/group", passwdLimit); err != nil {
		return ocirootfs.InitPlan{}, err
	}
	return ocirootfs.PlanInit(cfg, probe)
}

// writePlanFiles writes what the plan asks for through the rootfs guard.
func writePlanFiles(tree *lxc.RootTree, plan ocirootfs.InitPlan) error {
	for _, file := range plan.Files {
		var err error
		if file.Target != "" {
			err = tree.Symlink(file.Path, file.Target)
		} else {
			err = tree.WriteFile(file.Path, file.Content, os.FileMode(file.Mode))
		}
		if err != nil {
			return fmt.Errorf("compute: writing %s into the rootfs: %w", file.Path, err)
		}
	}
	return nil
}
