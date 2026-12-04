// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Limits on an uploaded bundle. A zip is decompressed in memory, so the
// uncompressed total is capped rather than trusted to the archive's headers.
const (
	MaxBundleBytes       = 8 << 20
	maxUncompressedBytes = 32 << 20
	maxZipFiles          = 2000
	maxDocuments         = 5000
	maxNameLength        = 200
)

// fileNameUnsafe is everything a zip entry name may not carry.
var fileNameUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// DecodeBundle reads a request's content into documents.
func DecodeBundle(format, content string) ([]Doc, error) {
	if len(content) > MaxBundleBytes*2 {
		return nil, ErrBundleTooBig
	}
	switch format {
	case "", FormatYAML:
		if len(content) > MaxBundleBytes {
			return nil, ErrBundleTooBig
		}
		return DecodeStream([]byte(content))
	case FormatZip:
		raw, err := base64.StdEncoding.DecodeString(content)
		if err != nil {
			return nil, fmt.Errorf("%w: zip content is not base64: %w", ErrBundle, err)
		}
		if len(raw) > MaxBundleBytes {
			return nil, ErrBundleTooBig
		}
		return DecodeZip(raw)
	default:
		return nil, fmt.Errorf("%w: format must be yaml or zip", ErrBundle)
	}
}

// DecodeStream reads a multi-document YAML stream. Unknown top-level fields are
// refused, so a typo in "metadata" is an error rather than a silently empty name.
func DecodeStream(data []byte) ([]Doc, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var docs []Doc
	for {
		var d Doc
		err := dec.Decode(&d)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrBundle, err)
		}
		if d.APIVersion == "" && d.Kind == "" && d.Metadata.Name == "" && d.Spec == nil {
			continue
		}
		if len(docs) >= maxDocuments {
			return nil, ErrBundleTooBig
		}
		spec, err := canonicalSpec(d.Spec)
		if err != nil {
			return nil, fmt.Errorf("%w: %s %q: %w", ErrBundle, d.Kind, d.Metadata.Name, err)
		}
		d.Spec = spec
		docs = append(docs, d)
	}
	return docs, nil
}

// DecodeZip reads every .yaml/.yml entry of a zip export, in any folder layout.
func DecodeZip(raw []byte) ([]Doc, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBundle, err)
	}
	if len(zr.File) > maxZipFiles {
		return nil, ErrBundleTooBig
	}
	var docs []Doc
	var total int64
	for _, f := range zr.File {
		ext := strings.ToLower(path.Ext(f.Name))
		if f.FileInfo().IsDir() || (ext != ".yaml" && ext != ".yml") {
			continue
		}
		data, err := readZipEntry(f, maxUncompressedBytes-total)
		if err != nil {
			return nil, err
		}
		total += int64(len(data))
		part, err := DecodeStream(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		docs = append(docs, part...)
		if len(docs) > maxDocuments {
			return nil, ErrBundleTooBig
		}
	}
	return docs, nil
}

// readZipEntry reads one entry, refusing it once it passes budget bytes.
func readZipEntry(f *zip.File, budget int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBundle, f.Name, err)
	}
	defer func() { closeutil.Report(rc.Close(), "zip entry") }()
	data, err := io.ReadAll(io.LimitReader(rc, budget+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBundle, f.Name, err)
	}
	if int64(len(data)) > budget {
		return nil, ErrBundleTooBig
	}
	return data, nil
}

// EncodeStream writes documents as one multi-document YAML stream.
func EncodeStream(docs []Doc) ([]byte, error) {
	if len(docs) == 0 {
		return []byte{}, nil
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	for _, d := range docs {
		if err := enc.Encode(d); err != nil {
			return nil, fmt.Errorf("encoding %s %q: %w", d.Kind, d.Metadata.Name, err)
		}
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("closing yaml stream: %w", err)
	}
	return buf.Bytes(), nil
}

// File is one exported document as a relative path and its YAML bytes.
type File struct {
	Name string
	Data []byte
}

// EncodeFiles renders one file per document, <dir>/<name>.yaml, in document order. Two
// resources with the same name get a numeric suffix on the file, never on metadata.name.
func EncodeFiles(docs []Doc, dirOf func(kind string) string) ([]File, error) {
	files := make([]File, 0, len(docs))
	used := map[string]bool{}
	for _, d := range docs {
		one, err := EncodeStream([]Doc{d})
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: zipEntryName(dirOf(d.Kind), d.Metadata.Name, used), Data: one})
	}
	return files, nil
}

// EncodeZip writes the EncodeFiles layout as a zip.
func EncodeZip(docs []Doc, dirOf func(kind string) string) ([]byte, error) {
	files, err := EncodeFiles(docs, dirOf)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, fmt.Errorf("adding %s to the export: %w", f.Name, err)
		}
		if _, err := w.Write(f.Data); err != nil {
			return nil, fmt.Errorf("writing %s: %w", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("closing the export zip: %w", err)
	}
	return buf.Bytes(), nil
}

// zipEntryName is a filesystem-safe, unique entry path for one document.
func zipEntryName(dir, name string, used map[string]bool) string {
	base := strings.Trim(fileNameUnsafe.ReplaceAllString(name, "-"), "-.")
	if base == "" {
		base = "resource"
	}
	candidate := dir + "/" + base + ".yaml"
	for i := 2; used[strings.ToLower(candidate)]; i++ {
		candidate = fmt.Sprintf("%s/%s-%d.yaml", dir, base, i)
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}
