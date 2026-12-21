// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// digestNewListMax caps how many new findings a digest names; the count above it stays exact.
const digestNewListMax = 20

// DigestFinding is one new finding a digest names.
type DigestFinding struct {
	VulnID       string
	Package      string
	Severity     string
	FixedVersion string
	Image        string
	Environment  string
}

// DigestImage is one row of a digest's top-images list.
type DigestImage struct {
	Image       string
	Environment string
	Critical    int
	High        int
	Medium      int
	Low         int
	Total       int
	// New is how many of the digest's new findings are in this image; a message that drops both counts them once.
	New int
}

// DigestContent is what one run of a digest found, before it is turned into a message.
type DigestContent struct {
	Digest       Digest
	Since        time.Time
	Scope        string
	Totals       map[string]int
	TotalCount   int
	NewCount     int
	New          []DigestFinding
	TopImages    []DigestImage
	includeNew   bool
	includeTotal bool
	includeTop   bool
}

// Empty reports whether every section the digest has switched on is empty.
func (c DigestContent) Empty() bool {
	return (!c.includeTotal || c.TotalCount == 0) &&
		(!c.includeNew || c.NewCount == 0) &&
		(!c.includeTop || len(c.TopImages) == 0)
}

// severitiesFrom lists the severities at or above floor, worst first.
func severitiesFrom(floor string) []string {
	for i, s := range digestSeverities {
		if s == floor {
			return digestSeverities[:i+1]
		}
	}
	return digestSeverities[:2]
}

// DigestSince is the time a digest's "new" section measures from: its last run, or its creation.
func DigestSince(d Digest) time.Time {
	for _, s := range []string{d.LastRunAt, d.CreatedAt} {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// digestFilter builds the SQL pieces every digest query shares: the latest completed scan of each
// image within the digest's environments, and the finding condition from its floor and switches.
type digestFilter struct {
	latest string
	cond   string
	args   []any
}

func newDigestFilter(d Digest) digestFilter {
	f := digestFilter{}
	envCond := ""
	if len(d.Environments) > 0 {
		envCond = " AND environment_id IN (" + placeholders(len(d.Environments)) + ")"
		for _, e := range d.Environments {
			f.args = append(f.args, e)
		}
	}
	f.latest = `(SELECT id, image_ref, environment_id, completed_at FROM (
	    SELECT id, image_ref, environment_id, completed_at,
	           ROW_NUMBER() OVER (PARTITION BY image_ref, environment_id ORDER BY completed_at DESC) AS rn
	    FROM scans WHERE status = 'completed'` + envCond + `) WHERE rn = 1)`
	sevs := severitiesFrom(d.SeverityFloor)
	f.cond = "v.severity IN (" + placeholders(len(sevs)) + ")"
	for _, s := range sevs {
		f.args = append(f.args, s)
	}
	if d.FixableOnly {
		yes := true
		f.cond += " AND " + fixableCond("v.fixed_version", &yes)
	}
	return f
}

// placeholders returns n comma-separated query markers.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// BuildDigest reads the findings a digest covers. since is where its "new" section starts.
func (s *Service) BuildDigest(ctx context.Context, d Digest, since time.Time) (DigestContent, error) {
	c := DigestContent{
		Digest: d, Since: since, Totals: map[string]int{},
		includeNew: d.IncludeNew, includeTotal: d.IncludeTotals, includeTop: d.IncludeTopImages,
	}
	f := newDigestFilter(d)
	if err := s.digestScope(ctx, d, &c); err != nil {
		return c, err
	}
	if err := s.digestTotals(ctx, f, &c); err != nil {
		return c, err
	}
	if d.IncludeTopImages {
		if err := s.digestTop(ctx, f, d.TopN, &c); err != nil {
			return c, err
		}
	}
	if d.IncludeNew {
		if err := s.digestNew(ctx, f, since, &c); err != nil {
			return c, err
		}
	}
	return c, nil
}

// digestScope names the environments the digest covers, for its header.
func (s *Service) digestScope(ctx context.Context, d Digest, c *DigestContent) error {
	if len(d.Environments) == 0 {
		c.Scope = ""
		return nil
	}
	args := make([]any, len(d.Environments))
	for i, e := range d.Environments {
		args[i] = e
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT name FROM environments WHERE id IN (`+placeholders(len(args))+`) ORDER BY name LIMIT 1000`, args...) // SQL identifier: only "?" markers are appended
	if err != nil {
		return fmt.Errorf("reading digest environments: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	var names []string
	for rows.Next() { // bounded by the LIMIT in the query
		var n string
		if err := rows.Scan(&n); err != nil {
			return fmt.Errorf("reading an environment name: %w", err)
		}
		names = append(names, n)
	}
	c.Scope = strings.Join(names, ", ")
	return rows.Err()
}

func (s *Service) digestTotals(ctx context.Context, f digestFilter, c *DigestContent) error {
	//nolint:gosec // G202: latest and cond are fixed fragments, every value is bound
	rows, err := s.db.QueryContext(ctx,
		`SELECT v.severity, COUNT(*) FROM scan_vulnerabilities v JOIN `+f.latest+` l ON l.id = v.scan_id
		 WHERE `+f.cond+` GROUP BY v.severity`, f.args...) // SQL identifier: fixed fragments only
	if err != nil {
		return fmt.Errorf("counting digest findings: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	for rows.Next() {                   // bounded by the severity set
		var sev string
		var n int
		if err := rows.Scan(&sev, &n); err != nil {
			return fmt.Errorf("reading a digest total: %w", err)
		}
		c.Totals[sev] = n
		c.TotalCount += n
	}
	return rows.Err()
}

func (s *Service) digestTop(ctx context.Context, f digestFilter, topN int, c *DigestContent) error {
	args := append(append([]any{}, f.args...), topN)
	//nolint:gosec // G202: latest and cond are fixed fragments, every value is bound
	rows, err := s.db.QueryContext(ctx,
		`SELECT l.image_ref, COALESCE(e.name, ''),
		        SUM(CASE WHEN v.severity = 'critical' THEN 1 ELSE 0 END), SUM(CASE WHEN v.severity = 'high' THEN 1 ELSE 0 END),
		        SUM(CASE WHEN v.severity = 'medium' THEN 1 ELSE 0 END), SUM(CASE WHEN v.severity = 'low' THEN 1 ELSE 0 END), COUNT(*)
		 FROM scan_vulnerabilities v JOIN `+f.latest+` l ON l.id = v.scan_id
		 LEFT JOIN environments e ON e.id = l.environment_id
		 WHERE `+f.cond+`
		 GROUP BY l.id, l.image_ref, e.name
		 ORDER BY 3 DESC, 4 DESC, 7 DESC, l.image_ref LIMIT ?`, args...) // SQL identifier: fixed fragments only
	if err != nil {
		return fmt.Errorf("ranking digest images: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	for rows.Next() {                   // bounded by topN in the query
		var im DigestImage
		if err := rows.Scan(&im.Image, &im.Environment, &im.Critical, &im.High, &im.Medium, &im.Low, &im.Total); err != nil {
			return fmt.Errorf("reading a digest image: %w", err)
		}
		c.TopImages = append(c.TopImages, im)
	}
	return rows.Err()
}

// newCond keeps a finding only when no earlier completed scan of the same image and environment,
// finished at or before since, already reported the same advisory on the same package.
const newCond = `l.completed_at > ? AND NOT EXISTS (
	SELECT 1 FROM scan_vulnerabilities pv JOIN scans ps ON ps.id = pv.scan_id
	WHERE ps.image_ref = l.image_ref AND ps.environment_id = l.environment_id AND ps.status = 'completed'
	  AND ps.completed_at <= ? AND pv.vuln_id = v.vuln_id AND pv.pkg_name = v.pkg_name)`

func (s *Service) digestNew(ctx context.Context, f digestFilter, since time.Time, c *DigestContent) error {
	stamp := since.UTC().Format(time.RFC3339)
	args := append(append([]any{}, f.args...), stamp, stamp)
	//nolint:gosec // G202: latest, cond and newCond are fixed fragments, every value is bound
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM scan_vulnerabilities v JOIN `+f.latest+` l ON l.id = v.scan_id
		 WHERE `+f.cond+` AND `+newCond, args...).Scan(&c.NewCount); err != nil { // SQL identifier: fixed fragments only
		return fmt.Errorf("counting new digest findings: %w", err)
	}
	if c.NewCount == 0 {
		return nil
	}
	args = append(args, digestNewListMax)
	//nolint:gosec // G202: latest, cond and newCond are fixed fragments, every value is bound
	rows, err := s.db.QueryContext(ctx,
		`SELECT v.vuln_id, v.pkg_name, v.severity, COALESCE(v.fixed_version, ''), l.image_ref, COALESCE(e.name, '')
		 FROM scan_vulnerabilities v JOIN `+f.latest+` l ON l.id = v.scan_id
		 LEFT JOIN environments e ON e.id = l.environment_id
		 WHERE `+f.cond+` AND `+newCond+`
		 ORDER BY CASE v.severity WHEN 'critical' THEN 1 WHEN 'high' THEN 2 WHEN 'medium' THEN 3 ELSE 4 END, v.vuln_id LIMIT ?`, args...) // SQL identifier: fixed fragments only
	if err != nil {
		return fmt.Errorf("listing new digest findings: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	for rows.Next() {                   // bounded by digestNewListMax in the query
		var fd DigestFinding
		if err := rows.Scan(&fd.VulnID, &fd.Package, &fd.Severity, &fd.FixedVersion, &fd.Image, &fd.Environment); err != nil {
			return fmt.Errorf("reading a new digest finding: %w", err)
		}
		c.New = append(c.New, fd)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return s.digestNewPerImage(ctx, f, args[:len(args)-1], c)
}

// digestNewPerImage records, on each top-image row, how many of the new findings sit in that image,
// so a message that has to leave both out counts those findings once.
func (s *Service) digestNewPerImage(ctx context.Context, f digestFilter, args []any, c *DigestContent) error {
	if len(c.TopImages) == 0 {
		return nil
	}
	//nolint:gosec // G202: latest, cond and newCond are fixed fragments, every value is bound
	rows, err := s.db.QueryContext(ctx,
		`SELECT l.image_ref, COALESCE(e.name, ''), COUNT(*)
		 FROM scan_vulnerabilities v JOIN `+f.latest+` l ON l.id = v.scan_id
		 LEFT JOIN environments e ON e.id = l.environment_id
		 WHERE `+f.cond+` AND `+newCond+`
		 GROUP BY l.id, l.image_ref, e.name LIMIT 100000`, args...) // SQL identifier: fixed fragments only
	if err != nil {
		return fmt.Errorf("counting new findings per image: %w", err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // a close error after a full read carries nothing to act on
	perImage := map[string]int{}
	for rows.Next() { // bounded by LIMIT 100000, one row per scanned image
		var image, env string
		var n int
		if err := rows.Scan(&image, &env, &n); err != nil {
			return fmt.Errorf("reading new findings per image: %w", err)
		}
		perImage[imageKey(image, env)] = n
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range c.TopImages {
		c.TopImages[i].New = perImage[imageKey(c.TopImages[i].Image, c.TopImages[i].Environment)]
	}
	return nil
}

// imageKey identifies one scanned image in one environment.
func imageKey(image, env string) string { return image + "\x00" + env }

// RenderDigest turns the content into a title and a plain-text body. The body uses "- " bullets and
// no other markup, so it reads the same in a chat channel that renders markdown and in an e-mail.
//
// The body is at most digestMaxBody characters, because chat providers refuse a longer message. Whole
// lines are dropped from the end and the last line says how many findings were left out.
func RenderDigest(c DigestContent) (title, body string) {
	return RenderDigestFor(c, digestMaxBody)
}

// RenderDigestFor is RenderDigest with the body held to limit characters, so a channel type that
// accepts a longer message than the default is not cut short and one that accepts less is not refused.
func RenderDigestFor(c DigestContent, limit int) (title, body string) {
	d := c.Digest
	title = "McHarbor scan digest: " + d.Name
	var lines []digestLine
	add := func(kind lineKind, format string, args ...any) *digestLine {
		lines = append(lines, digestLine{text: fmt.Sprintf(format, args...), kind: kind})
		return &lines[len(lines)-1]
	}
	scope := c.Scope
	if scope == "" {
		scope = "all environments"
	}
	scopeLine := fmt.Sprintf("Scope: %s. Severity: %s and above", scope, d.SeverityFloor)
	if d.FixableOnly {
		scopeLine += ", fixable only"
	}
	add(lineScope, "%s.", scopeLine)
	if c.includeTotal {
		add(lineBlank, "")
		add(lineHeader, "Findings in the latest scan of each image: %d", c.TotalCount)
		for _, sev := range digestSeverities {
			if n := c.Totals[sev]; n > 0 {
				add(lineRow, "- %s: %d", sev, n)
			}
		}
	}
	if c.includeNew {
		add(lineBlank, "")
		add(lineHeader, "New since %s: %d", c.Since.UTC().Format("2006-01-02 15:04 UTC"), c.NewCount)
		for _, f := range c.New {
			line := fmt.Sprintf("- %s (%s) in %s on %s", f.VulnID, f.Severity, f.Package, f.Image)
			if f.Environment != "" {
				line += " [" + f.Environment + "]"
			}
			if f.FixedVersion != "" {
				line += ", fixed in " + f.FixedVersion
			}
			add(lineRow, "%s", line).newIn = imageKey(f.Image, f.Environment)
		}
	}
	if c.includeTop {
		add(lineBlank, "")
		add(lineHeader, "Top %d images", d.TopN)
		for i, im := range c.TopImages {
			line := fmt.Sprintf("%d. %s", i+1, im.Image)
			if im.Environment != "" {
				line += " [" + im.Environment + "]"
			}
			row := add(lineRow, "%s: %d critical, %d high, %d medium, %d low", line, im.Critical, im.High, im.Medium, im.Low)
			row.image, row.total, row.imageNew = imageKey(im.Image, im.Environment), im.Total, im.New
		}
		if len(c.TopImages) == 0 {
			add(lineRow, "- none")
		}
	}
	newCount := 0
	if c.includeNew {
		newCount = c.NewCount
	}
	return title, fitDigest(lines, newCount, limit)
}

// digestMaxBody is the longest digest message body in characters for a channel type with no entry
// in digestChannelLimits: the strictest chat limit, with headroom for the title.
const digestMaxBody = 1900

// lineKind says what a digest line is, so trimming can drop a section header whose rows are gone.
type lineKind int

const (
	// lineRow is a listed entry: a severity count, a new finding or a top image.
	lineRow lineKind = iota
	// lineHeader opens a section.
	lineHeader
	// lineBlank separates sections.
	lineBlank
	// lineScope is the first line, which always stays.
	lineScope
)

// digestLine is one line of a digest body.
type digestLine struct {
	text string
	kind lineKind
	// newIn is set on a new-finding row: the image (and environment) the finding is in.
	newIn string
	// image, total and imageNew are set on a top-images row: which image it stands for, how many
	// findings it holds, and how many of those are new findings.
	image    string
	total    int
	imageNew int
}

// hiddenFindings counts the distinct findings the message leaves unlisted when only kept (a prefix
// of lines) is shown. A finding can be in two places, as a new-finding row and inside a top-image
// row, and counts once. The hidden findings are those of the dropped image rows, less the ones a
// shown new row lists, plus the new findings no shown row lists and no dropped image row holds;
// the shown-new-in-dropped-image terms cancel, leaving
// image findings + (new findings - shown new rows) - new findings inside the dropped images.
func hiddenFindings(lines []digestLine, kept int, newCount int) int {
	imageFindings, imageNew := 0, 0
	for _, l := range lines[kept:] {
		if l.image != "" {
			imageFindings += l.total
			imageNew += l.imageNew
		}
	}
	shownNew := 0
	for _, l := range lines[:kept] {
		if l.newIn != "" {
			shownNew++
		}
	}
	return imageFindings + (newCount - shownNew) - imageNew
}

// fitDigest joins lines into a body of at most limit characters. When lines have to go, or new
// findings are already unlisted, it drops whole lines from the end, drops a section header whose
// rows are all gone, and closes with the "and N more" line. newCount is how many new findings exist.
func fitDigest(lines []digestLine, newCount, limit int) string {
	join := func(kept int) string {
		parts := make([]string, 0, kept+1)
		for _, l := range lines[:kept] {
			parts = append(parts, l.text)
		}
		if more := hiddenFindings(lines, kept, newCount); more > 0 {
			parts = append(parts, i18n.Tf(i18n.Default, MsgDigestMore, more))
		}
		return strings.TrimRight(strings.Join(parts, "\n"), "\n")
	}
	kept := len(lines)
	trimmed := false
	for kept > 0 && utf8.RuneCountInString(join(kept)) > limit {
		kept--
		trimmed = true
	}
	if trimmed {
		for kept > 0 && (lines[kept-1].kind == lineHeader || lines[kept-1].kind == lineBlank) {
			kept--
		}
	}
	return join(kept)
}
