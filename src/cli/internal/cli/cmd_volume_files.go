// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// volumeFilesCommand is the file browser of one volume. It lives under `volume files`
// rather than as `volume ls|get|rm`, because those names already list, show and remove
// whole volumes, and `volume rm data` must never mean something else when ":path" is missing.
func volumeFilesCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "files",
		Short: "Browse, download, upload and delete files inside a volume",
		Long: "Files inside a Docker volume, read through a short-lived helper container.\n" +
			"A target is <volume>[:<path>], the path relative to the volume root.\n\n" +
			"ls and get need volumes.browse in the environment; put and rm need volumes.write.\n" +
			"Symbolic links are listed but never followed. Downloads stop at 512 MiB.",
	}
	root.AddCommand(volumeFilesLs(g), volumeFilesGet(g), volumeFilesPut(g), volumeFilesRm(g))
	return root
}

// splitVolumeTarget splits <volume>[:<path>]; a volume name never holds a colon.
func splitVolumeTarget(arg string) (string, string, error) {
	volume, rel, _ := strings.Cut(arg, ":")
	if volume == "" {
		return "", "", usageError("%q names no volume; use <volume>[:<path>]", arg)
	}
	return volume, strings.Trim(rel, "/"), nil
}

func volumeFilesPath(volume, suffix string) string {
	return "/api/volumes/" + url.PathEscape(volume) + "/files" + suffix
}

func volumeFilesQuery(a *API, rel string) url.Values {
	q := url.Values{}
	if rel != "" {
		q.Set("path", rel)
	}
	if env := a.env(); env != nil {
		q.Set("env", *env)
	}
	return q
}

func volumeFilesLs(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "ls <volume>[:<path>]", Short: "List one folder of a volume (at most 1,000 entries)", Args: cobra.ExactArgs(1),
		Example: "  mcharbor volume files ls data --env prod\n  mcharbor volume files ls data:config -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			volume, rel, err := splitVolumeTarget(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "volumesFilesList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, volumeFilesPath(volume, ""), volumeFilesQuery(a, rel), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			if m, ok := v.(map[string]any); ok && m["truncated"] == true {
				emitf(g.stderr, "Only the first 1,000 entries of this folder are listed.\n")
			}
			return p.List(listItemsPreferring(v, "entries"), []Column{
				{Header: "TYPE", Path: "type"}, {Header: "NAME", Path: "name"}, {Header: "SIZE", Path: "size"},
				{Header: "MODE", Path: "mode"}, {Header: "MODIFIED", Path: "modTime"}, {Header: "LINK", Path: "linkTarget"},
			})
		},
	}
}

func volumeFilesGet(g *globals) *cobra.Command {
	var outFile string
	var force bool
	cmd := &cobra.Command{
		Use: "get <volume>:<path>", Short: "Download a file, or a folder as a tar (at most 512 MiB)", Args: cobra.ExactArgs(1),
		Example: "  mcharbor volume files get data:config/app.yml --env prod\n" +
			"  mcharbor volume files get data:config --output-file config.tar\n  mcharbor volume files get data:app.yml --output-file - | less",
		RunE: func(cmd *cobra.Command, args []string) error {
			volume, rel, err := splitVolumeTarget(args[0])
			if err != nil {
				return err
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, err := a.rawGet(ctx, volumeFilesPath(volume, "/download"), volumeFilesQuery(a, rel), nil)
			if err != nil {
				return transportError("volumesFilesDownload", err)
			}
			defer func() { warnErr(resp.Body.Close()) }()
			if resp.StatusCode >= 400 {
				body, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
				if rerr != nil {
					return transportError("volumesFilesDownload", rerr)
				}
				return apiError("volumesFilesDownload", resp, body)
			}
			isTar := strings.HasPrefix(resp.Header.Get("Content-Type"), "application/x-tar")
			if outFile == "-" {
				if stdoutIsTerminal() {
					return usageError("refusing to write a download to a terminal; pass --output-file <file>")
				}
				_, err := copyDownload(g.stdout, resp.Body, isTar)
				return err
			}
			if outFile == "" {
				outFile = downloadName(resp, rel, volume)
			}
			return writeDownload(g, outFile, resp.Body, force, isTar)
		},
	}
	cmd.Flags().StringVar(&outFile, "output-file", "", "file to write; - writes to stdout; the server's file name when omitted")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite a file that already exists")
	return cmd
}

// downloadName is the server's file name, reduced to one element so it cannot place the file
// outside the current folder.
func downloadName(resp *http.Response, rel, volume string) string {
	name := ""
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			name = params["filename"]
		}
	}
	if name == "" {
		name = filepath.Base(rel)
		if rel == "" {
			name = volume + ".tar"
		}
	}
	name = filepath.Base(filepath.Clean(name))
	if name == "." || name == ".." || name == string(filepath.Separator) {
		name = volume + ".download"
	}
	return name
}

// tarEnd is the end-of-archive marker every complete tar carries: two 512-byte zero blocks.
const tarEnd = 1024

// tailWriter keeps the last tarEnd bytes written through it.
type tailWriter struct{ tail []byte }

func (t *tailWriter) Write(p []byte) (int, error) {
	t.tail = append(t.tail, p...)
	if len(t.tail) > tarEnd {
		t.tail = t.tail[len(t.tail)-tarEnd:]
	}
	return len(p), nil
}

// copyDownload copies a download and, for a folder's tar, checks that it ends with the
// end-of-archive blocks: the server cuts a folder short when it passes the cap, and a short tar
// must not pass for a whole one.
func copyDownload(dst io.Writer, body io.Reader, isTar bool) (int64, error) {
	tail := &tailWriter{}
	n, err := io.Copy(io.MultiWriter(dst, tail), body)
	if err != nil {
		return n, transportError("volumesFilesDownload", err)
	}
	if isTar && (len(tail.tail) < tarEnd || n%512 != 0 || !bytes.Equal(tail.tail, make([]byte, tarEnd))) {
		return n, &Error{Code: ExitRemote, Operation: "volumesFilesDownload",
			Message: "the folder archive is incomplete: the server stopped before its end (a folder over 512 MiB is cut short)"}
	}
	return n, nil
}

func writeDownload(g *globals, outFile string, body io.Reader, force, isTar bool) error {
	flags := os.O_CREATE | os.O_WRONLY | os.O_EXCL
	if force {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(outFile, flags, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return usageError("%s already exists; pass --force to overwrite it", outFile)
		}
		return usageError("creating %s: %v", outFile, err)
	}
	n, err := copyDownload(f, body, isTar)
	warnErr(f.Close())
	if err != nil {
		// A partial file looks like a finished one in a directory listing, so it does not stay.
		warnErr(os.Remove(outFile))
		return err
	}
	emitf(g.stderr, "Wrote %d bytes to %s.\n", n, outFile)
	return nil
}

func volumeFilesPut(g *globals) *cobra.Command {
	var overwrite bool
	cmd := &cobra.Command{
		Use: "put <local-file>... <volume>[:<folder>]", Short: "Upload local files into a folder of a volume (at most 512 MiB)",
		Args:    cobra.MinimumNArgs(2),
		Example: "  mcharbor volume files put app.yml data:config --env prod\n  mcharbor volume files put a.txt b.txt data --overwrite",
		RunE: func(cmd *cobra.Command, args []string) error {
			volume, rel, err := splitVolumeTarget(args[len(args)-1])
			if err != nil {
				return err
			}
			locals := args[:len(args)-1]
			for _, l := range locals {
				if st, err := os.Stat(l); err != nil || !st.Mode().IsRegular() {
					return usageError("%s is not a readable file", l)
				}
			}
			target := volume + ":" + rel
			return g.runAction(cmd, "volumesFilesUpload", Reversible, "upload into", target, func(ctx context.Context, a *API) (*http.Response, error) {
				pr, pw := io.Pipe()
				mw := multipart.NewWriter(pw)
				go func() { pw.CloseWithError(writeMultipartFiles(mw, locals)) }()
				q := volumeFilesQuery(a, rel)
				if overwrite {
					q.Set("overwrite", "true")
				}
				resp, err := a.rawUpload(ctx, http.MethodPost, volumeFilesPath(volume, "/upload"), q, mw.FormDataContentType(), pr)
				warnErr(pr.Close())
				return resp, err
			})
		},
	}
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace files that already exist")
	return cmd
}

// writeMultipartFiles streams each local file as a "files" part, so a large upload is never held
// in memory.
func writeMultipartFiles(mw *multipart.Writer, locals []string) error {
	for _, l := range locals {
		part, err := mw.CreateFormFile("files", filepath.Base(l))
		if err != nil {
			return err
		}
		f, err := os.Open(l)
		if err != nil {
			return err
		}
		_, err = io.Copy(part, f)
		warnErr(f.Close())
		if err != nil {
			return fmt.Errorf("reading %s: %w", l, err)
		}
	}
	return mw.Close()
}

func volumeFilesRm(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "rm <volume>:<path>", Aliases: []string{"delete"}, Short: "Delete a file, a link or a folder with everything in it (irreversible)",
		Args:    cobra.ExactArgs(1),
		Example: "  mcharbor volume files rm data:cache --env prod --confirm data:cache",
		RunE: func(cmd *cobra.Command, args []string) error {
			volume, rel, err := splitVolumeTarget(args[0])
			if err != nil {
				return err
			}
			if rel == "" {
				return usageError("name a path inside the volume; the volume root cannot be deleted (use `volume remove` for the whole volume)")
			}
			target := volume + ":" + rel
			return g.runAction(cmd, "volumesFilesDelete", Irreversible, "delete", target, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, volumeFilesPath(volume, ""), volumeFilesQuery(a, rel), nil)
			})
		},
	}
}
