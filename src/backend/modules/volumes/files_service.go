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
	"io/fs"
	"log/slog"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// helperPurpose is the helper label value of the file browser's containers; the janitor sweeps on it.
const helperPurpose = "volume-files"

// sweepEvery is how often an environment is swept; a helper older than helperctr.JanitorAge is a
// leftover, because helperctr.MaxLifetime ends every live one before that.
const sweepEvery = 10 * time.Minute

// ownerReadBytes bounds what is read of a folder's archive to learn its owner: the first header
// is the folder itself, and the rest of the recursive archive is never wanted.
const ownerReadBytes = 64 << 10

// writeCaps are the only capabilities a started helper gets: rm and mv as root still need to pass
// file permissions and the sticky bit on files other users own.
var writeCaps = []string{"DAC_OVERRIDE", "FOWNER"}

// volumeNameRe is Docker's own rule for a volume name.
var volumeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)

// Refusals the file browser maps to its own codes.
var (
	ErrFileNotFound     = errors.New("volumes: file or folder not found")
	ErrFileSymlink      = errors.New("volumes: symbolic links are never followed")
	ErrNotADirectory    = errors.New("volumes: not a folder")
	ErrIsADirectory     = errors.New("volumes: is a folder")
	ErrFileNotRegular   = errors.New("volumes: not a regular file")
	ErrFileNotText      = errors.New("volumes: not UTF-8 text")
	ErrFileExists       = errors.New("volumes: name already taken")
	ErrRootRefused      = errors.New("volumes: the volume root cannot be renamed or deleted")
	ErrUploadEmpty      = errors.New("volumes: upload holds no files")
	ErrBindBackedVolume = errors.New("volumes: volume is a bind mount of a host folder")
	errVolumeName       = fmt.Errorf("volumes: invalid volume name: %w", cerrdefs.ErrNotFound)
)

// fileDocker is the slice of the Docker client the file browser needs; every call travels the
// remote-agent transport as a plain request or a streamed body.
type fileDocker interface {
	helperctr.Docker
	VolumeInspect(ctx context.Context, name string, opts client.VolumeInspectOptions) (client.VolumeInspectResult, error)
	ContainerStatPath(ctx context.Context, id string, opts client.ContainerStatPathOptions) (client.ContainerStatPathResult, error)
	CopyFromContainer(ctx context.Context, id string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error)
	CopyToContainer(ctx context.Context, id string, opts client.CopyToContainerOptions) (client.CopyToContainerResult, error)
}

type fileLimits struct {
	download int64
	edit     int64
	list     listLimits
}

// FileService reads and writes files inside Docker volumes through helper containers.
type FileService struct {
	docker func(ctx context.Context, envID string) (fileDocker, error)
	logger *slog.Logger
	now    func() time.Time
	limits fileLimits

	mu    sync.Mutex
	swept map[string]time.Time
}

// NewFileService builds the service on a per-environment Docker client getter.
func NewFileService(docker func(ctx context.Context, envID string) (fileDocker, error), logger *slog.Logger) *FileService {
	return &FileService{
		docker: docker,
		logger: logger,
		now:    time.Now,
		limits: fileLimits{download: maxDownloadBytes, edit: maxEditBytes, list: defaultListLimits},
		swept:  map[string]time.Time{},
	}
}

// FileListing is one folder of a volume.
type FileListing struct {
	Path      string      `json:"path"`
	Entries   []FileEntry `json:"entries"`
	Truncated bool        `json:"truncated"`
	// RunningContainers names the running containers that mount the volume, for the warning a
	// write shows first.
	RunningContainers []string `json:"runningContainers"`
}

// TextFile is a file opened in the editor.
type TextFile struct {
	Path    string    `json:"path"`
	Content string    `json:"content"`
	Size    int64     `json:"size"`
	Mode    string    `json:"mode"`
	ModTime time.Time `json:"modTime"`
}

// DownloadMeta is what the handler needs to set headers before the bytes flow.
type DownloadMeta struct {
	Name string
	Dir  bool
	Size int64
}

// UploadFile is one file of an upload, already spooled so its size is known.
type UploadFile struct {
	Name string
	Size int64
	Body io.Reader
}

// session is one operation's daemon and the facts every operation checks first.
type session struct {
	d       fileDocker
	volume  string
	image   string
	running []string
	// size is the volume's size when the daemon reports it, else -1.
	size int64
}

// open validates the volume and makes the helper image available. A volume McHarbor itself
// depends on, a secret volume or a bind of a host folder is refused before any helper exists.
func (s *FileService) open(ctx context.Context, envID, name string) (*session, error) {
	if !volumeNameRe.MatchString(name) {
		return nil, errVolumeName
	}
	d, err := s.docker(ctx, envID)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	vol, err := d.VolumeInspect(callCtx, name, client.VolumeInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("inspecting volume %s: %w", name, err)
	}
	if truthy(vol.Volume.Labels[coredocker.ProtectedLabel]) || vol.Volume.Labels[coredocker.SecretVolumeLabel] != "" {
		return nil, coredocker.ErrProtectedResource
	}
	if bindBacked(vol.Volume.Options) {
		return nil, ErrBindBackedVolume
	}
	users, err := d.ContainerList(callCtx, client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("volume", name)})
	if err != nil {
		return nil, fmt.Errorf("listing the containers of volume %s: %w", name, err)
	}
	sess := &session{d: d, volume: name, running: []string{}, size: -1}
	if u := vol.Volume.UsageData; u != nil && u.Size >= 0 {
		sess.size = u.Size
	}
	for _, c := range users.Items {
		if coredocker.IsMcHarborHelper(c.Labels) {
			continue
		}
		if coredocker.IsMcHarborContainer(c.Names, c.Image, c.Labels) || coredocker.IsAgentContainer(c.Names, c.Image, c.Labels) || truthy(c.Labels[coredocker.ProtectedLabel]) {
			return nil, coredocker.ErrProtectedResource
		}
		if c.State == "running" && len(c.Names) > 0 {
			sess.running = append(sess.running, strings.TrimPrefix(c.Names[0], "/"))
		}
	}
	s.sweep(ctx, envID, d)
	if sess.image, err = helperctr.Resolve(ctx, d); err != nil {
		return nil, err
	}
	return sess, nil
}

func truthy(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "true" || v == "1" || v == "yes"
}

// bindBacked reports a local volume whose options make it a bind of a host folder; browsing it
// would browse the host, which the design rules out.
func bindBacked(opts map[string]string) bool {
	if strings.EqualFold(opts["type"], "none") {
		return true
	}
	for _, o := range strings.Split(opts["o"], ",") {
		if o = strings.TrimSpace(o); o == "bind" || o == "rbind" {
			return true
		}
	}
	return false
}

// sweep is the lazy janitor: the first operation on an environment, and then one every
// sweepEvery, removes helpers a crash or a lost removal left behind.
func (s *FileService) sweep(ctx context.Context, envID string, d fileDocker) {
	now := s.now()
	s.mu.Lock()
	last, ok := s.swept[envID]
	if ok && now.Sub(last) < sweepEvery {
		s.mu.Unlock()
		return
	}
	s.swept[envID] = now
	s.mu.Unlock()
	n, err := helperctr.Sweep(ctx, d, helperPurpose, helperctr.JanitorAge, now)
	if err != nil {
		s.logger.Warn("volume files: sweeping leftover helpers failed", "env", envID, "error", err)
		return
	}
	if n > 0 {
		s.logger.Info("volume files: removed leftover helpers", "env", envID, "count", n)
	}
}

func (sess *session) spec(readOnly bool) helperctr.Spec {
	sp := helperctr.Spec{Purpose: helperPurpose, Volume: sess.volume, Target: helperMount, ReadOnly: readOnly, Image: sess.image}
	if !readOnly {
		sp.CapAdd = writeCaps
	}
	return sp
}

func notFound(err error) error {
	if cerrdefs.IsNotFound(err) {
		return fmt.Errorf("%w: %w", ErrFileNotFound, err)
	}
	return err
}

// stat reads one path's metadata without following a link in its last element.
func (sess *session) stat(ctx context.Context, id, rel string) (fs.FileMode, error) {
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := sess.d.ContainerStatPath(callCtx, id, client.ContainerStatPathOptions{Path: containerPath(rel)})
	if err != nil {
		return 0, notFound(err)
	}
	return res.Stat.Mode, nil
}

// exists reports whether rel is present; any error other than "not found" is returned.
func (sess *session) exists(ctx context.Context, id, rel string) (fs.FileMode, bool, error) {
	mode, err := sess.stat(ctx, id, rel)
	if errors.Is(err, ErrFileNotFound) {
		return 0, false, nil
	}
	return mode, err == nil, err
}

// walk checks every folder above rel: each must exist, be a folder and not be a link, so the
// daemon's own link resolution never carries a request somewhere the caller did not name.
func (sess *session) walk(ctx context.Context, id, rel string) error {
	if rel == "" {
		return nil
	}
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		mode, err := sess.stat(ctx, id, path.Join(parts[:i]...))
		if err != nil {
			return err
		}
		if mode&fs.ModeSymlink != 0 {
			return ErrFileSymlink
		}
		if !mode.IsDir() {
			return ErrNotADirectory
		}
	}
	return nil
}

// folder checks that rel is a reachable folder, not a link, and returns its owner.
func (sess *session) folder(ctx context.Context, id, rel string) (fileOwner, error) {
	if err := sess.walk(ctx, id, rel); err != nil {
		return fileOwner{}, err
	}
	h, mode, err := sess.firstHeader(ctx, id, rel)
	if err != nil {
		return fileOwner{}, err
	}
	if mode&fs.ModeSymlink != 0 {
		return fileOwner{}, ErrFileSymlink
	}
	if !mode.IsDir() {
		return fileOwner{}, ErrNotADirectory
	}
	return fileOwner{uid: h.Uid, gid: h.Gid}, nil
}

// firstHeader reads the archive header of rel itself, with its stat mode, and closes the stream:
// at most ownerReadBytes are read, never the folder's recursive contents.
func (sess *session) firstHeader(ctx context.Context, id, rel string) (*tar.Header, fs.FileMode, error) {
	res, err := sess.d.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: containerPath(rel)})
	if err != nil {
		return nil, 0, notFound(err)
	}
	defer closeQuietly(res.Content)
	h, err := tar.NewReader(&budgetReader{r: res.Content, max: ownerReadBytes}).Next()
	if err != nil {
		return nil, 0, fmt.Errorf("reading the header of %s: %w", containerPath(rel), err)
	}
	return h, res.Stat.Mode, nil
}

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("volume files: closing an archive stream failed", "error", err)
	}
}

// List returns one folder of the volume, at most 1,000 entries.
func (s *FileService) List(ctx context.Context, envID, name, rawPath string) (FileListing, error) {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return FileListing{}, err
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return FileListing{}, err
	}
	out := FileListing{Path: rel, RunningContainers: sess.running}
	err = helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		if err := sess.walk(ctx, id, rel); err != nil {
			return err
		}
		res, err := sess.d.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: containerPath(rel)})
		if err != nil {
			return notFound(err)
		}
		defer closeQuietly(res.Content)
		if res.Stat.Mode&fs.ModeSymlink != 0 {
			return ErrFileSymlink
		}
		if !res.Stat.Mode.IsDir() {
			return ErrNotADirectory
		}
		listing, err := listTar(res.Content, path.Base(containerPath(rel)), s.limits.list)
		if err != nil {
			return err
		}
		out.Entries, out.Truncated = listing.Entries, listing.Truncated
		return nil
	})
	return out, err
}

// Download streams one file, or one folder as a tar, to the writer start returns. start runs
// once the entry is known to be allowed, so an error before it can still be a JSON response.
func (s *FileService) Download(ctx context.Context, envID, name, rawPath string, start func(DownloadMeta) (io.Writer, error)) error {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return err
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	return helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		if err := sess.walk(ctx, id, rel); err != nil {
			return err
		}
		res, err := sess.d.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: containerPath(rel)})
		if err != nil {
			return notFound(err)
		}
		defer closeQuietly(res.Content)
		base := path.Base(containerPath(rel))
		switch mode := res.Stat.Mode; {
		case mode&fs.ModeSymlink != 0:
			return ErrFileSymlink
		case mode.IsDir():
			outBase := base
			if rel == "" {
				outBase = name
				// The daemon reports the size of some volumes; past the cap, refuse before any
				// byte is sent. Any other folder's size is learnt only while it streams.
				if sess.size > s.limits.download {
					return ErrFileTooLarge
				}
			}
			w, err := start(DownloadMeta{Name: outBase + ".tar", Dir: true})
			if err != nil {
				return err
			}
			return copyFolderTar(w, res.Content, base, s.limits.download, outBase)
		case mode.IsRegular():
			if res.Stat.Size > s.limits.download {
				return ErrFileTooLarge
			}
			h, body, err := readTarFile(res.Content, base, s.limits.download)
			if err != nil {
				return err
			}
			w, err := start(DownloadMeta{Name: base, Size: h.Size})
			if err != nil {
				return err
			}
			if _, err := io.Copy(w, body); err != nil {
				return fmt.Errorf("streaming %s: %w", rel, err)
			}
			return nil
		default:
			return ErrFileNotRegular
		}
	})
}

// isText is the editor's rule: valid UTF-8 with no NUL byte.
func isText(b []byte) bool { return utf8.Valid(b) && !bytes.ContainsRune(b, 0) }

// readRegular opens rel as a regular file of at most limit bytes and returns its header and body.
func (sess *session) readRegular(ctx context.Context, id, rel string, limit int64) (*tar.Header, []byte, error) {
	if err := sess.walk(ctx, id, rel); err != nil {
		return nil, nil, err
	}
	res, err := sess.d.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: containerPath(rel)})
	if err != nil {
		return nil, nil, notFound(err)
	}
	defer closeQuietly(res.Content)
	switch mode := res.Stat.Mode; {
	case mode&fs.ModeSymlink != 0:
		return nil, nil, ErrFileSymlink
	case mode.IsDir():
		return nil, nil, ErrIsADirectory
	case !mode.IsRegular():
		return nil, nil, ErrFileNotRegular
	case res.Stat.Size > limit:
		return nil, nil, ErrFileTooLarge
	}
	h, body, err := readTarFile(res.Content, path.Base(rel), limit)
	if err != nil {
		return nil, nil, err
	}
	b, err := io.ReadAll(body)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", rel, err)
	}
	return h, b, nil
}

// ReadText opens a text file of at most 1 MiB for the editor.
func (s *FileService) ReadText(ctx context.Context, envID, name, rawPath string) (TextFile, error) {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return TextFile{}, err
	}
	if rel == "" {
		return TextFile{}, ErrIsADirectory
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return TextFile{}, err
	}
	var out TextFile
	err = helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		h, b, err := sess.readRegular(ctx, id, rel, s.limits.edit)
		if err != nil {
			return err
		}
		if !isText(b) {
			return ErrFileNotText
		}
		out = TextFile{Path: rel, Content: string(b), Size: h.Size, Mode: fmt.Sprintf("%04o", h.Mode&0o7777), ModTime: h.ModTime.UTC()}
		return nil
	})
	return out, err
}

// WriteText saves the editor's content over an existing text file, keeping its owner and mode.
func (s *FileService) WriteText(ctx context.Context, envID, name, rawPath, content string) error {
	if int64(len(content)) > s.limits.edit {
		return ErrFileTooLarge
	}
	if !isText([]byte(content)) {
		return ErrFileNotText
	}
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrIsADirectory
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	return helperctr.With(ctx, sess.d, sess.spec(false), func(ctx context.Context, id string) error {
		h, old, err := sess.readRegular(ctx, id, rel, s.limits.edit)
		if err != nil {
			return err
		}
		if !isText(old) {
			return ErrFileNotText
		}
		parent, base := parentOf(rel)
		var buf bytes.Buffer
		owner := fileOwner{uid: h.Uid, gid: h.Gid, mode: h.Mode & 0o7777}
		if err := writeFileTar(&buf, base, owner, strings.NewReader(content), int64(len(content))); err != nil {
			return err
		}
		return sess.copyTo(ctx, id, parent, &buf)
	})
}

func (sess *session) copyTo(ctx context.Context, id, dir string, content io.Reader) error {
	if _, err := sess.d.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: containerPath(dir), Content: content}); err != nil {
		return fmt.Errorf("writing into %s: %w", containerPath(dir), err)
	}
	return nil
}

// Upload writes files into a folder. A name already taken is refused unless overwrite is set,
// and a folder or a link is never replaced by a file.
func (s *FileService) Upload(ctx context.Context, envID, name, rawDir string, files []UploadFile, overwrite bool) error {
	dir, err := cleanRelPath(rawDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return ErrUploadEmpty
	}
	if len(files) > maxUploadFiles {
		return ErrFileTooLarge
	}
	seen := map[string]bool{}
	for _, f := range files {
		if err := validName(f.Name); err != nil || seen[f.Name] {
			return ErrFileNameInvalid
		}
		seen[f.Name] = true
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	return helperctr.With(ctx, sess.d, sess.spec(false), func(ctx context.Context, id string) error {
		owner, err := sess.folder(ctx, id, dir)
		if err != nil {
			return err
		}
		// A new file takes the folder's owner and 0644; a replaced file keeps its own owner and mode.
		owners := make([]fileOwner, len(files))
		for i, f := range files {
			target := path.Join(dir, f.Name)
			mode, found, err := sess.exists(ctx, id, target)
			if err != nil {
				return err
			}
			owners[i] = fileOwner{uid: owner.uid, gid: owner.gid, mode: 0o644}
			if !found {
				continue
			}
			if !overwrite || !mode.IsRegular() {
				return fmt.Errorf("%w: %s", ErrFileExists, f.Name)
			}
			h, _, err := sess.firstHeader(ctx, id, target)
			if err != nil {
				return err
			}
			owners[i] = fileOwner{uid: h.Uid, gid: h.Gid, mode: h.Mode & 0o7777}
		}
		pr, pw := io.Pipe()
		done := make(chan error, 1)
		go func() {
			done <- writeUploadTar(pw, files, owners)
		}()
		err = sess.copyTo(ctx, id, dir, pr)
		// Closing the reader unblocks the writer goroutine if the daemon stopped reading early.
		if cerr := pr.CloseWithError(errors.New("volume files: upload finished")); cerr != nil {
			slog.Debug("volume files: closing the upload pipe failed", "error", cerr)
		}
		if werr := <-done; err == nil && werr != nil {
			err = werr
		}
		return err
	})
}

// writeUploadTar streams every upload file into one archive and closes pw with the result, so
// the reader always ends and the goroutine writing it always returns.
func writeUploadTar(pw *io.PipeWriter, files []UploadFile, owners []fileOwner) error {
	tw := tar.NewWriter(pw)
	var err error
	for i, f := range files {
		o := owners[i]
		h := &tar.Header{Name: f.Name, Typeflag: tar.TypeReg, Mode: o.mode, Size: f.Size, Uid: o.uid, Gid: o.gid, ModTime: time.Now(), Format: tar.FormatPAX}
		if err = tw.WriteHeader(h); err != nil {
			break
		}
		if _, err = io.CopyN(tw, f.Body, f.Size); err != nil {
			break
		}
	}
	if err == nil {
		err = tw.Close()
	}
	if cerr := pw.CloseWithError(err); cerr != nil {
		slog.Debug("volume files: closing the upload archive failed", "error", cerr)
	}
	return err
}

// Mkdir creates one empty folder whose parent already exists.
func (s *FileService) Mkdir(ctx context.Context, envID, name, rawPath string) error {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrFileExists
	}
	parent, base := parentOf(rel)
	if err := validName(base); err != nil {
		return err
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	return helperctr.With(ctx, sess.d, sess.spec(false), func(ctx context.Context, id string) error {
		owner, err := sess.folder(ctx, id, parent)
		if err != nil {
			return err
		}
		if _, found, err := sess.exists(ctx, id, rel); err != nil || found {
			if err == nil {
				err = ErrFileExists
			}
			return err
		}
		var buf bytes.Buffer
		if err := writeDirTar(&buf, base, owner); err != nil {
			return err
		}
		return sess.copyTo(ctx, id, parent, &buf)
	})
}

// Rename gives a file, folder or link a new name in the same folder.
func (s *FileService) Rename(ctx context.Context, envID, name, rawPath, newName string) error {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrRootRefused
	}
	if err := validName(newName); err != nil {
		return err
	}
	parent, _ := parentOf(rel)
	target := path.Join(parent, newName)
	if target == rel {
		return ErrFileExists
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	err = helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		if err := sess.walk(ctx, id, rel); err != nil {
			return err
		}
		if _, err := sess.stat(ctx, id, rel); err != nil {
			return err
		}
		if _, found, err := sess.exists(ctx, id, target); err != nil || found {
			if err == nil {
				err = ErrFileExists
			}
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	// -T: never move into a folder that appeared under the target name; -n: never replace one.
	if err := sess.run(ctx, []string{"mv", "-n", "-T", "--", containerPath(rel), containerPath(target)}); err != nil {
		return err
	}
	// mv -n exits 0 without moving when the target appeared after the checks above, so a source
	// that is still there means the name was taken.
	return helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		_, stillThere, err := sess.exists(ctx, id, rel)
		if err != nil {
			return err
		}
		if stillThere {
			return fmt.Errorf("%w: %s appeared before the move", ErrFileExists, newName)
		}
		return nil
	})
}

// Delete removes a file, a link (not its target) or a folder with everything in it.
func (s *FileService) Delete(ctx context.Context, envID, name, rawPath string) error {
	rel, err := cleanRelPath(rawPath)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrRootRefused
	}
	sess, err := s.open(ctx, envID, name)
	if err != nil {
		return err
	}
	err = helperctr.With(ctx, sess.d, sess.spec(true), func(ctx context.Context, id string) error {
		if err := sess.walk(ctx, id, rel); err != nil {
			return err
		}
		_, err := sess.stat(ctx, id, rel)
		return err
	})
	if err != nil {
		return err
	}
	return sess.run(ctx, []string{"rm", "-rf", "--", containerPath(rel)})
}

// run starts a write helper for one argv command and turns a non-zero exit into an error.
func (sess *session) run(ctx context.Context, cmd []string) error {
	code, out, err := helperctr.Run(ctx, sess.d, sess.spec(false), cmd)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s exited %d: %s", cmd[0], code, strings.TrimSpace(out))
	}
	return nil
}
