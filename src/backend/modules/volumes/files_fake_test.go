// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// memNode is one file, folder or link inside the fake volume; the key "" is its root.
type memNode struct {
	typ      byte
	body     []byte
	mode     int64
	uid, gid int
	link     string
	mtime    time.Time
}

// memDocker is a daemon with one volume held in memory. It speaks the archive API the way
// Docker does (entries rebased on the path's base name) and runs rm and mv for started helpers.
type memDocker struct {
	mu           sync.Mutex
	volumes      map[string]volume.Volume
	files        map[string]*memNode
	listed       []container.Summary
	live         map[string]client.ContainerCreateOptions
	created      []client.ContainerCreateOptions
	removed      int
	started      [][]string
	copiedTo     []string
	imageMissing bool
	pullErr      error
	listCalls    int
	nextID       int
	archiveRead  int64
	// beforeMove runs, under the lock, just before a started helper's mv; a test uses it to
	// create the target between the checks and the move.
	beforeMove func(m *memDocker)
}

func newMemDocker() *memDocker {
	now := time.Unix(1_700_000_000, 0)
	return &memDocker{
		volumes: map[string]volume.Volume{"data": {Name: "data", Driver: "local"}},
		files:   map[string]*memNode{"": {typ: tar.TypeDir, mode: 0o755, mtime: now}},
		live:    map[string]client.ContainerCreateOptions{},
	}
}

func (m *memDocker) put(rel string, n *memNode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n.mtime.IsZero() {
		n.mtime = time.Unix(1_700_000_000, 0)
	}
	if n.mode == 0 {
		n.mode = 0o644
		if n.typ == tar.TypeDir {
			n.mode = 0o755
		}
	}
	m.files[rel] = n
}

func (m *memDocker) file(rel string) *memNode {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files[rel]
}

func (m *memDocker) liveHelpers() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.live)
}

func relOf(p string) (string, bool) {
	if p == helperMount {
		return "", true
	}
	return strings.CutPrefix(p, helperMount+"/")
}

func (m *memDocker) helper(id string) (client.ContainerCreateOptions, error) {
	o, ok := m.live[id]
	if !ok {
		return o, fmt.Errorf("no such container: %s: %w", id, cerrdefs.ErrNotFound)
	}
	return o, nil
}

func (m *memDocker) ImageInspect(_ context.Context, ref string, _ ...client.ImageInspectOption) (client.ImageInspectResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.imageMissing || ref != helperctr.Image {
		return client.ImageInspectResult{}, cerrdefs.ErrNotFound
	}
	return client.ImageInspectResult{}, nil
}

type memPull struct{ io.ReadCloser }

func (memPull) JSONMessages(context.Context) iter.Seq2[jsonstream.Message, error] {
	return func(func(jsonstream.Message, error) bool) {}
}
func (memPull) Wait(context.Context) error { return nil }

func (m *memDocker) ImagePull(context.Context, string, client.ImagePullOptions) (client.ImagePullResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pullErr != nil {
		return nil, m.pullErr
	}
	m.imageMissing = false
	return memPull{io.NopCloser(strings.NewReader(""))}, nil
}

func (m *memDocker) VolumeInspect(_ context.Context, name string, _ client.VolumeInspectOptions) (client.VolumeInspectResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.volumes[name]
	if !ok {
		return client.VolumeInspectResult{}, fmt.Errorf("no such volume %s: %w", name, cerrdefs.ErrNotFound)
	}
	return client.VolumeInspectResult{Volume: v}, nil
}

func (m *memDocker) ContainerCreate(_ context.Context, opts client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.volumes[opts.HostConfig.Mounts[0].Source]; !ok {
		return client.ContainerCreateResult{}, errors.New("test: a helper would have created a missing volume")
	}
	m.nextID++
	id := fmt.Sprintf("helper%d", m.nextID)
	m.live[id] = opts
	m.created = append(m.created, opts)
	return client.ContainerCreateResult{ID: id}, nil
}

func (m *memDocker) ContainerRemove(_ context.Context, id string, _ client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.live, id)
	m.removed++
	return client.ContainerRemoveResult{}, nil
}

func (m *memDocker) ContainerList(_ context.Context, opts client.ContainerListOptions) (client.ContainerListResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listCalls++
	var out []container.Summary
	for _, c := range m.listed {
		keep := true
		for v := range opts.Filters["volume"] {
			keep = false
			for _, mt := range c.Mounts {
				if mt.Name == v {
					keep = true
				}
			}
		}
		for l := range opts.Filters["label"] {
			k, v, _ := strings.Cut(l, "=")
			if c.Labels[k] != v {
				keep = false
			}
		}
		if keep {
			out = append(out, c)
		}
	}
	return client.ContainerListResult{Items: out}, nil
}

func (m *memDocker) ContainerStatPath(_ context.Context, id string, opts client.ContainerStatPathOptions) (client.ContainerStatPathResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.helper(id); err != nil {
		return client.ContainerStatPathResult{}, err
	}
	rel, ok := relOf(opts.Path)
	if !ok || m.files[rel] == nil {
		return client.ContainerStatPathResult{}, fmt.Errorf("stat %s: %w", opts.Path, cerrdefs.ErrNotFound)
	}
	return client.ContainerStatPathResult{Stat: statOf(rel, m.files[rel])}, nil
}

func statOf(rel string, n *memNode) container.PathStat {
	mode := os.FileMode(n.mode)
	switch n.typ {
	case tar.TypeDir:
		mode |= os.ModeDir
	case tar.TypeSymlink:
		mode |= os.ModeSymlink
	}
	return container.PathStat{Name: path.Base("/v/" + rel), Size: int64(len(n.body)), Mode: mode, Mtime: n.mtime, LinkTarget: n.link}
}

func headerOf(name string, n *memNode) *tar.Header {
	h := &tar.Header{Name: name, Typeflag: n.typ, Mode: n.mode, Uid: n.uid, Gid: n.gid, ModTime: n.mtime, Linkname: n.link}
	if n.typ == tar.TypeReg {
		h.Size = int64(len(n.body))
	}
	if n.typ == tar.TypeDir {
		h.Name += "/"
	}
	return h
}

func (m *memDocker) CopyFromContainer(_ context.Context, id string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.helper(id); err != nil {
		return client.CopyFromContainerResult{}, err
	}
	rel, ok := relOf(opts.SourcePath)
	root := m.files[rel]
	if !ok || root == nil {
		return client.CopyFromContainerResult{}, fmt.Errorf("archive %s: %w", opts.SourcePath, cerrdefs.ErrNotFound)
	}
	base := path.Base(opts.SourcePath)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	write := func(name string, n *memNode) {
		if err := tw.WriteHeader(headerOf(name, n)); err != nil {
			panic(err)
		}
		if n.typ == tar.TypeReg {
			if _, err := tw.Write(n.body); err != nil {
				panic(err)
			}
		}
	}
	write(base, root)
	if root.typ == tar.TypeDir {
		var keys []string
		prefix := rel + "/"
		if rel == "" {
			prefix = ""
		}
		for k := range m.files {
			if k != "" && k != rel && strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			write(base+"/"+strings.TrimPrefix(k, prefix), m.files[k])
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	return client.CopyFromContainerResult{Content: io.NopCloser(&countedReader{r: &buf, n: &m.archiveRead}), Stat: statOf(rel, root)}, nil
}

// countedReader adds every byte read from an archive to n, so a test can see how much of an
// archive an operation actually consumed.
type countedReader struct {
	r io.Reader
	n *int64
}

func (c *countedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	*c.n += int64(n)
	return n, err
}

func (m *memDocker) CopyToContainer(_ context.Context, id string, opts client.CopyToContainerOptions) (client.CopyToContainerResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.helper(id)
	if err != nil {
		return client.CopyToContainerResult{}, err
	}
	if o.HostConfig.Mounts[0].ReadOnly {
		return client.CopyToContainerResult{}, errors.New("mounted volume is marked read-only")
	}
	dest, ok := relOf(opts.DestinationPath)
	if d := m.files[dest]; !ok || d == nil || d.typ != tar.TypeDir {
		return client.CopyToContainerResult{}, fmt.Errorf("destination %s: %w", opts.DestinationPath, cerrdefs.ErrNotFound)
	}
	m.copiedTo = append(m.copiedTo, opts.DestinationPath)
	tr := tar.NewReader(opts.Content)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return client.CopyToContainerResult{}, err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
			return client.CopyToContainerResult{}, errors.New("test: an archive entry escaped its folder")
		}
		key := path.Join(dest, name)
		n := &memNode{typ: h.Typeflag, mode: h.Mode, uid: h.Uid, gid: h.Gid, mtime: h.ModTime, link: h.Linkname}
		if h.Typeflag == tar.TypeReg {
			n.body, err = io.ReadAll(tr)
			if err != nil {
				return client.CopyToContainerResult{}, err
			}
		}
		m.files[key] = n
	}
	return client.CopyToContainerResult{}, nil
}

func (m *memDocker) ContainerStart(_ context.Context, id string, _ client.ContainerStartOptions) (client.ContainerStartResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.helper(id)
	if err != nil {
		return client.ContainerStartResult{}, err
	}
	cmd := o.Config.Cmd
	m.started = append(m.started, cmd)
	switch {
	case len(cmd) == 4 && cmd[0] == "rm" && cmd[1] == "-rf" && cmd[2] == "--":
		rel, _ := relOf(cmd[3])
		for k := range m.files {
			if k == rel || strings.HasPrefix(k, rel+"/") {
				delete(m.files, k)
			}
		}
	case len(cmd) == 6 && cmd[0] == "mv" && cmd[1] == "-n" && cmd[2] == "-T" && cmd[3] == "--":
		from, _ := relOf(cmd[4])
		to, _ := relOf(cmd[5])
		if m.beforeMove != nil {
			m.beforeMove(m)
		}
		if m.files[to] != nil {
			// mv -n leaves both alone and still exits 0 when the target exists.
			return client.ContainerStartResult{}, nil
		}
		moved := map[string]*memNode{}
		for k, n := range m.files {
			if k == from || strings.HasPrefix(k, from+"/") {
				moved[to+strings.TrimPrefix(k, from)] = n
				delete(m.files, k)
			}
		}
		for k, n := range moved {
			m.files[k] = n
		}
	default:
		return client.ContainerStartResult{}, fmt.Errorf("test: unexpected helper command %v", cmd)
	}
	return client.ContainerStartResult{}, nil
}

func (m *memDocker) ContainerWait(context.Context, string, client.ContainerWaitOptions) client.ContainerWaitResult {
	res := make(chan container.WaitResponse, 1)
	res <- container.WaitResponse{StatusCode: 0}
	return client.ContainerWaitResult{Result: res, Error: make(chan error)}
}

func (m *memDocker) ContainerLogs(context.Context, string, client.ContainerLogsOptions) (client.ContainerLogsResult, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
