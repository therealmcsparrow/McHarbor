// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/notify"
)

type digestFixture struct {
	db    *sql.DB
	store *DigestStore
	svc   *Service
	now   time.Time
}

func newDigestFixture(t *testing.T) *digestFixture {
	t.Helper()
	svc, database := newTestService(t)
	for _, id := range []string{"env-a", "env-b"} {
		if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, "name-"+id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"ch1", "ch2", "bad"} {
		if _, err := database.Exec(`INSERT INTO communication_channels (id, name, channel_type, created_at, updated_at) VALUES (?, ?, 'ntfy', 'x', 'x')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	f := &digestFixture{db: database, store: NewDigestStore(database), svc: svc, now: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	f.store.now = func() time.Time { return f.now }
	return f
}

func validDigest() DigestInput {
	return DigestInput{
		Name: "Weekly", Enabled: true, Channels: []string{"ch1"}, SeverityFloor: "high",
		IncludeNew: true, IncludeTotals: true, IncludeTopImages: true, Cron: "0 8 * * 1",
	}
}

func TestDigestValidation(t *testing.T) {
	f := newDigestFixture(t)
	ctx := context.Background()
	cases := []struct {
		name   string
		mutate func(*DigestInput)
		want   error
	}{
		{"valid weekly", func(*DigestInput) {}, nil},
		{"valid hourly", func(in *DigestInput) { in.Cron = "0 * * * *" }, nil},
		{"every 15 minutes is the floor", func(in *DigestInput) { in.Cron = "*/15 * * * *" }, nil},
		{"blank name", func(in *DigestInput) { in.Name = "  " }, ErrDigestName},
		{"name over 120 characters", func(in *DigestInput) { in.Name = strings.Repeat("n", 121) }, ErrDigestName},
		{"not a cron", func(in *DigestInput) { in.Cron = "every day" }, ErrDigestCron},
		{"every 5 minutes", func(in *DigestInput) { in.Cron = "*/5 * * * *" }, ErrDigestInterval},
		{"every minute", func(in *DigestInput) { in.Cron = "* * * * *" }, ErrDigestInterval},
		{"a disabled digest is checked too", func(in *DigestInput) { in.Enabled = false; in.Cron = "* * * * *" }, ErrDigestInterval},
		{"unknown severity", func(in *DigestInput) { in.SeverityFloor = "urgent" }, ErrDigestSeverity},
		{"no channel", func(in *DigestInput) { in.Channels = nil }, ErrDigestNoChannel},
		{"unknown channel", func(in *DigestInput) { in.Channels = []string{"nope"} }, ErrDigestUnknownChannel},
		{"unknown environment", func(in *DigestInput) { in.Environments = []string{"nope"} }, ErrDigestUnknownEnv},
		{"nothing switched on", func(in *DigestInput) { in.IncludeNew, in.IncludeTotals, in.IncludeTopImages = false, false, false }, ErrDigestNoContent},
		{"top N too large", func(in *DigestInput) { in.TopN = 101 }, ErrDigestTopN},
	}
	for _, c := range cases {
		in := validDigest()
		c.mutate(&in)
		_, err := f.store.Create(ctx, in)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.want)
		}
	}
	if list := listDigests(t, f.store); len(list) != 3 {
		t.Errorf("only the three valid digests may be stored, got %d", len(list))
	}
}

func TestDigestIntervalLooksAWeekAheadAndRefusesACronThatNeverRuns(t *testing.T) {
	f := newDigestFixture(t)
	f.now = time.Date(2026, 12, 17, 0, 0, 0, 0, time.Local)
	ctx := context.Background()

	// Twelve runs in, this still looks fine: the 10 minute gap (20:50 to 21:00) comes later in the day.
	sneaky := validDigest()
	sneaky.Cron = "0,50 0,2,4,6,8,10,12,14,16,18,20,21 * * *"
	if _, err := f.store.Create(ctx, sneaky); !errors.Is(err, ErrDigestInterval) {
		t.Errorf("a schedule with a 10 minute gap on its first day: error = %v, want ErrDigestInterval", err)
	}

	daily := validDigest()
	daily.Cron = "0 8 * * *"
	if _, err := f.store.Create(ctx, daily); err != nil {
		t.Errorf("a plain daily schedule was refused: %v", err)
	}
	never := validDigest()
	never.Cron = "0 0 31 2 *"
	if _, err := f.store.Create(ctx, never); !errors.Is(err, ErrDigestCron) {
		t.Errorf("31 February: error = %v, want ErrDigestCron", err)
	}
	if got := shortestDigestGap("0 0 31 2 *", f.now); got != 0 {
		t.Errorf("the gap of a cron that never runs = %v, want 0 so it fails the interval check", got)
	}
}

func TestDigestDefaultsAndNextRun(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	in.TopN = 0
	d, err := f.store.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if d.TopN != 10 {
		t.Errorf("top N default = %d, want 10", d.TopN)
	}
	// Cron runs in the server's local time zone.
	if want := time.Date(2026, 12, 21, 8, 0, 0, 0, time.Local).UTC().Format(time.RFC3339); d.NextRunAt != want {
		t.Errorf("next run = %q, want the coming Monday 08:00 local, %s", d.NextRunAt, want)
	}
	in.Enabled = false
	off, err := f.store.Update(context.Background(), d.ID, in)
	if err != nil || off.NextRunAt != "" {
		t.Fatalf("a disabled digest has no next run: %+v %v", off, err)
	}
	if _, err := f.store.Update(context.Background(), "missing", in); !errors.Is(err, ErrDigestMissing) {
		t.Errorf("updating a missing digest: %v", err)
	}
}

type fakeSender struct {
	mu    sync.Mutex
	sent  []notify.ChannelRequest
	badID string
}

func (s *fakeSender) SendChannel(_ context.Context, req notify.ChannelRequest) (*notify.Delivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.ChannelID == s.badID {
		return nil, errors.New("channel is down")
	}
	s.sent = append(s.sent, req)
	return &notify.Delivery{TargetID: req.ChannelID}, nil
}

func (s *fakeSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

func (f *digestFixture) runner(sender digestSender, leader func(context.Context) bool) *DigestRunner {
	r := NewDigestRunner(f.store, f.svc, sender, nil, leader, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return f.now }
	return r
}

// dueDigest stores a digest and moves the clock to just after its next run.
func (f *digestFixture) dueDigest(t *testing.T, in DigestInput) *Digest {
	t.Helper()
	d, err := f.store.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	next, err := time.Parse(time.RFC3339, d.NextRunAt)
	if err != nil {
		t.Fatal(err)
	}
	f.now = next.Add(time.Minute)
	return d
}

func (f *digestFixture) seedFindings(t *testing.T) {
	t.Helper()
	// An old scan that already knew CVE-OLD, and a newer one that adds CVE-NEW.
	seedScan(t, f.db, "old", "app:1", "env-a", f.now.Add(-30*24*time.Hour), seedVuln{"CVE-OLD", "openssl", "critical", "3.0.12"})
	seedScan(t, f.db, "new", "app:1", "env-a", f.now.Add(24*time.Hour),
		seedVuln{"CVE-OLD", "openssl", "critical", "3.0.12"},
		seedVuln{"CVE-NEW", "zlib", "high", ""},
		seedVuln{"CVE-LOW", "curl", "low", "8.5.0"})
	seedScan(t, f.db, "other", "app:2", "env-b", f.now.Add(24*time.Hour), seedVuln{"CVE-ENVB", "bash", "critical", "5.2"})
}

func TestDigestRunnerFiresADueDigestOnceAcrossNodes(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	in.Channels = []string{"ch1", "ch2"}
	f.dueDigest(t, in)
	f.seedFindings(t)
	sender := &fakeSender{}

	// Two nodes that both think they are the leader, and a repeat tick on each.
	a, b := f.runner(sender, nil), f.runner(sender, nil)
	for _, r := range []*DigestRunner{a, b, a, b} {
		r.Tick(context.Background())
	}
	a.Wait()
	b.Wait()

	if got := sender.count(); got != 2 {
		t.Fatalf("a due digest must reach each of its 2 channels exactly once, sent %d", got)
	}
	list := listDigests(t, f.store)
	if list[0].LastResult == nil || list[0].LastResult.Sent != 2 || list[0].LastRunAt == "" {
		t.Fatalf("the run was not recorded: %+v", list[0])
	}
	if list[0].NextRunAt <= f.now.Format(time.RFC3339) {
		t.Errorf("the claim must move the next run on, still %s", list[0].NextRunAt)
	}
}

func TestDigestClaimIsCompareAndSwap(t *testing.T) {
	f := newDigestFixture(t)
	f.dueDigest(t, validDigest())
	ctx := context.Background()
	// Two nodes read the same due list before either claims.
	seenByA, err := f.store.due(ctx, f.now)
	if err != nil || len(seenByA) != 1 {
		t.Fatalf("due = %v, %v", seenByA, err)
	}
	seenByB := seenByA
	first, err := f.store.claim(ctx, seenByA[0], f.now)
	if err != nil || !first {
		t.Fatalf("the first claim must win: %v %v", first, err)
	}
	second, err := f.store.claim(ctx, seenByB[0], f.now)
	if err != nil || second {
		t.Fatalf("a second claim of the same run must lose: %v %v", second, err)
	}
}

func TestDigestRunnerIsLeaderOnly(t *testing.T) {
	f := newDigestFixture(t)
	f.dueDigest(t, validDigest())
	f.seedFindings(t)
	sender := &fakeSender{}
	follower := f.runner(sender, func(context.Context) bool { return false })
	follower.Tick(context.Background())
	follower.Wait()
	if sender.count() != 0 {
		t.Fatal("a follower node sent a digest")
	}
	list := listDigests(t, f.store)
	if list[0].LastRunAt != "" {
		t.Fatal("a follower claimed the run")
	}
	leader := f.runner(sender, func(context.Context) bool { return true })
	leader.Tick(context.Background())
	leader.Wait()
	if sender.count() != 1 {
		t.Fatalf("the leader must still be able to send it, sent %d", sender.count())
	}
}

func TestDigestRunnerSkipsADisabledDigest(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	d := f.dueDigest(t, in)
	in.Enabled = false
	if _, err := f.store.Update(context.Background(), d.ID, in); err != nil {
		t.Fatal(err)
	}
	f.seedFindings(t)
	sender := &fakeSender{}
	r := f.runner(sender, nil)
	r.Tick(context.Background())
	r.Wait()
	if sender.count() != 0 {
		t.Fatal("a disabled digest was sent")
	}
}

func TestDigestEmptyIsSkippedUnlessSendWhenEmpty(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	d := f.dueDigest(t, in)
	sender := &fakeSender{}
	r := f.runner(sender, nil)
	r.Tick(context.Background())
	r.Wait()
	if sender.count() != 0 {
		t.Fatalf("an empty digest was sent: %+v", sender.sent)
	}
	list := listDigests(t, f.store)
	if list[0].LastResult == nil || list[0].LastResult.Skipped != skippedEmpty {
		t.Fatalf("the skip must be recorded: %+v", list[0].LastResult)
	}

	in.SendWhenEmpty = true
	if _, err := f.store.Update(context.Background(), d.ID, in); err != nil {
		t.Fatal(err)
	}
	next, err := time.Parse(time.RFC3339, mustGet(t, f.store, d.ID).NextRunAt)
	if err != nil {
		t.Fatal(err)
	}
	f.now = next.Add(time.Minute)
	r.Tick(context.Background())
	r.Wait()
	if sender.count() != 1 {
		t.Fatalf("send-when-empty must send the empty digest, sent %d", sender.count())
	}
}

func listDigests(t *testing.T, st *DigestStore) []Digest {
	t.Helper()
	list, err := st.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func mustGet(t *testing.T, st *DigestStore, id string) *Digest {
	t.Helper()
	d, err := st.Get(context.Background(), id)
	if err != nil || d == nil {
		t.Fatalf("Get(%s) = %v, %v", id, d, err)
	}
	return d
}

func TestDigestOneFailingChannelDoesNotStopTheRest(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	in.Channels = []string{"bad", "ch1"}
	f.dueDigest(t, in)
	f.seedFindings(t)
	sender := &fakeSender{badID: "bad"}
	r := f.runner(sender, nil)
	r.Tick(context.Background())
	r.Wait()
	if sender.count() != 1 || sender.sent[0].ChannelID != "ch1" {
		t.Fatalf("the healthy channel must still receive the digest: %+v", sender.sent)
	}
	list := listDigests(t, f.store)
	res := list[0].LastResult
	if res == nil || res.Sent != 1 || len(res.Failed) != 1 || !strings.Contains(res.Failed[0], "bad") {
		t.Fatalf("the failure must be recorded against its channel: %+v", res)
	}
}

func TestDigestThatReachedNobodyKeepsItsWindowSoNothingIsLost(t *testing.T) {
	f := newDigestFixture(t)
	in := validDigest()
	in.Channels = []string{"bad"}
	in.Environments = []string{"env-a"}
	d := f.dueDigest(t, in)
	f.seedFindings(t)
	down := &fakeSender{badID: "bad"}
	r := f.runner(down, nil)
	r.Tick(context.Background())
	r.Wait()

	got := mustGet(t, f.store, d.ID)
	if got.LastRunAt != "" {
		t.Fatalf("a run that reached no channel moved the window to %s", got.LastRunAt)
	}
	if got.LastResult == nil || got.LastResult.Sent != 0 || len(got.LastResult.Failed) != 1 || got.LastResult.At == "" {
		t.Fatalf("the failure and its time must be recorded in last_result: %+v", got.LastResult)
	}

	// The channel recovers: the next run still carries what the failed one would have.
	next, err := time.Parse(time.RFC3339, got.NextRunAt)
	if err != nil {
		t.Fatal(err)
	}
	f.now = next.Add(time.Minute)
	up := &fakeSender{}
	healthy := f.runner(up, nil)
	healthy.Tick(context.Background())
	healthy.Wait()
	// The only channel is still "bad" to the store, so the sender decides; it now accepts everything.
	if up.count() != 1 || !strings.Contains(up.sent[0].Message, "CVE-NEW") {
		t.Fatalf("the findings of the failed run were lost: %+v", up.sent)
	}
	if after := mustGet(t, f.store, d.ID); after.LastRunAt == "" {
		t.Fatal("a successful run must advance the window")
	}
}

func TestDigestBodyStaysUnderTheChatLimitAndSaysWhatWasLeftOut(t *testing.T) {
	d := Digest{Name: "Big", SeverityFloor: "high", TopN: 100, IncludeNew: true, IncludeTotals: true, IncludeTopImages: true}
	c := DigestContent{
		Digest: d, Since: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Totals: map[string]int{"critical": 300, "high": 700},
		TotalCount: 1000, NewCount: 500, includeNew: true, includeTotal: true, includeTop: true,
	}
	for i := 0; i < digestNewListMax; i++ {
		c.New = append(c.New, DigestFinding{VulnID: fmt.Sprintf("CVE-2026-%04d", i), Package: "a-rather-long-package-name", Severity: "critical",
			FixedVersion: "1.2.3", Image: "registry.example.test/team/service-name", Environment: "production"})
	}
	for i := 0; i < 100; i++ {
		c.TopImages = append(c.TopImages, DigestImage{Image: fmt.Sprintf("registry.example.test/team/service-%03d", i), Environment: "production", Critical: 3, High: 4, Total: 7})
	}

	_, body := RenderDigest(c)
	if n := utf8.RuneCountInString(body); n > digestMaxBody {
		t.Fatalf("the body is %d characters, over the %d cap", n, digestMaxBody)
	}
	lines := strings.Split(body, "\n")
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "…and ") || !strings.HasSuffix(last, " more findings in McHarbor") {
		t.Fatalf("the last line = %q, want the \"…and N more findings in McHarbor\" line", last)
	}
	// N is exact: 500 new findings and 100 images with 7 findings each, minus what is listed.
	var n int
	if _, err := fmt.Sscanf(last, "…and %d more findings in McHarbor", &n); err != nil {
		t.Fatal(err)
	}
	listedNew, listedImages := 0, 0
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "- CVE-"):
			listedNew++
		case l != "" && l[0] >= '0' && l[0] <= '9' && strings.Contains(l, ". registry"):
			listedImages++
		}
	}
	if want := (500 - listedNew) + (100-listedImages)*7; n != want {
		t.Errorf("the line says %d more, but %d new findings and %d images are listed, so %d are left out", n, listedNew, listedImages, want)
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "- CVE-") && !strings.HasSuffix(l, "fixed in 1.2.3") {
			t.Errorf("a line was cut in the middle: %q", l)
		}
	}
}

// overlapLines is a digest whose three new findings all sit in the one top image, which holds five findings.
func overlapLines() []digestLine {
	return []digestLine{
		{text: "Scope: all.", kind: lineScope},
		{text: "", kind: lineBlank},
		{text: "New since x: 3", kind: lineHeader},
		{text: "- CVE-1 (high) in a on img", kind: lineRow, newIn: "img"},
		{text: "- CVE-2 (high) in b on img", kind: lineRow, newIn: "img"},
		{text: "- CVE-3 (high) in c on img", kind: lineRow, newIn: "img"},
		{text: "", kind: lineBlank},
		{text: "Top 1 images", kind: lineHeader},
		{text: "1. img: 0 critical, 5 high, 0 medium, 0 low", kind: lineRow, image: "img", total: 5, imageNew: 3},
	}
}

func moreLine(t *testing.T, body string) int {
	t.Helper()
	lines := strings.Split(body, "\n")
	var n int
	if _, err := fmt.Sscanf(lines[len(lines)-1], "…and %d more findings in McHarbor", &n); err != nil {
		t.Fatalf("no \"and N more\" line at the end of:\n%s", body)
	}
	return n
}

func TestMoreCountsAFindingOnceWhenItIsInTheNewListAndATopImage(t *testing.T) {
	// Everything but the scope line is dropped: the five findings of img include the three new ones.
	if n := moreLine(t, fitDigest(overlapLines(), 3, 40)); n != 5 {
		t.Errorf("N = %d, want 5 distinct findings, not 3 new + 5 in the image = 8", n)
	}
	// Two new rows stay listed and the image row goes: three of the image's findings are not listed anywhere.
	limit := utf8.RuneCountInString(strings.Join([]string{"Scope: all.", "", "New since x: 3", "- CVE-1 (high) in a on img", "- CVE-2 (high) in b on img", "…and 3 more findings in McHarbor"}, "\n"))
	body := fitDigest(overlapLines(), 3, limit)
	if !strings.Contains(body, "CVE-2") || strings.Contains(body, "CVE-3") || strings.Contains(body, "Top 1") {
		t.Fatalf("the cut is not where the test expects:\n%s", body)
	}
	if n := moreLine(t, body); n != 3 {
		t.Errorf("N = %d, want 3 (5 in the image, 2 of them listed)", n)
	}
	// Nothing dropped but new findings beyond the list: they are the only hidden ones.
	if n := moreLine(t, fitDigest(overlapLines()[:6], 7, 5000)); n != 4 {
		t.Errorf("N = %d, want 4 (7 new, 3 listed)", n)
	}
}

func TestATrimmedSectionLosesItsHeaderToo(t *testing.T) {
	body := fitDigest(overlapLines(), 3, 60)
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "New since") || strings.HasPrefix(l, "Top ") {
			t.Errorf("a header was left with no rows under it: %q\nin:\n%s", l, body)
		}
	}
	lines := strings.Split(body, "\n")
	if lines[0] != "Scope: all." || !strings.HasPrefix(lines[len(lines)-1], "…and ") {
		t.Errorf("the scope line and the closing line must remain:\n%s", body)
	}
	// With room for one row of the second section, its header stays.
	keepTop := fitDigest(overlapLines(), 0, 5000)
	if !strings.Contains(keepTop, "Top 1 images") || !strings.Contains(keepTop, "New since x: 3") {
		t.Errorf("an untrimmed digest lost a header:\n%s", keepTop)
	}
}

func TestSmallDigestIsNotTrimmed(t *testing.T) {
	c := DigestContent{Digest: Digest{Name: "S", SeverityFloor: "high", TopN: 10}, Since: time.Now(), Totals: map[string]int{"high": 1},
		TotalCount: 1, includeTotal: true}
	_, body := RenderDigest(c)
	if strings.Contains(body, "more findings") {
		t.Errorf("a small digest gained a trailer:\n%s", body)
	}
}

func buildFor(t *testing.T, f *digestFixture, in DigestInput, since time.Time) DigestContent {
	t.Helper()
	in.TopN = max(in.TopN, 10)
	d, err := f.store.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.svc.BuildDigest(context.Background(), *d, since)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDigestContentRespectsEnvironmentsFloorAndSwitches(t *testing.T) {
	f := newDigestFixture(t)
	f.seedFindings(t)
	since := f.now // the "old" scan is before it, the "new" and "other" ones after

	all := buildFor(t, f, validDigest(), since)
	if all.Totals["critical"] != 2 || all.Totals["high"] != 1 || all.Totals["low"] != 0 {
		t.Errorf("floor high over all environments: totals = %v, want 2 critical, 1 high and no low", all.Totals)
	}

	in := validDigest()
	in.Environments = []string{"env-a"}
	scoped := buildFor(t, f, in, since)
	if scoped.Totals["critical"] != 1 || scoped.TotalCount != 2 {
		t.Errorf("env-a only: totals = %v, want CVE-ENVB left out", scoped.Totals)
	}
	for _, im := range scoped.TopImages {
		if im.Image == "app:2" {
			t.Errorf("an image of env-b is in an env-a digest: %+v", im)
		}
	}
	_, body := RenderDigest(scoped)
	if strings.Contains(body, "CVE-ENVB") || strings.Contains(body, "app:2") {
		t.Errorf("the message leaks another environment:\n%s", body)
	}

	in = validDigest()
	in.Environments = []string{"env-a"}
	in.FixableOnly = true
	fixable := buildFor(t, f, in, since)
	if fixable.TotalCount != 1 || fixable.Totals["critical"] != 1 {
		t.Errorf("fixable only: totals = %v, want just CVE-OLD", fixable.Totals)
	}

	in = validDigest()
	in.SeverityFloor = "low"
	in.Environments = []string{"env-a"}
	low := buildFor(t, f, in, since)
	if low.Totals["low"] != 1 {
		t.Errorf("floor low must include low findings: %v", low.Totals)
	}
}

func TestDigestNewMeansNotSeenBeforeThePreviousDigest(t *testing.T) {
	f := newDigestFixture(t)
	f.seedFindings(t)
	in := validDigest()
	in.Environments = []string{"env-a"}
	c := buildFor(t, f, in, f.now)
	if c.NewCount != 1 || len(c.New) != 1 || c.New[0].VulnID != "CVE-NEW" {
		t.Fatalf("new = %d %+v, want only CVE-NEW (CVE-OLD was already in the scan before the last digest)", c.NewCount, c.New)
	}
	if len(c.TopImages) != 1 || c.TopImages[0].New != 1 {
		t.Errorf("the top image must say one of its findings is new, so a trimmed message counts it once: %+v", c.TopImages)
	}
	later := buildFor(t, f, in, f.now.Add(48*time.Hour))
	if later.NewCount != 0 {
		t.Fatalf("nothing is new after the latest scan, got %d", later.NewCount)
	}
}

func TestDigestTopImagesAreRankedAndCapped(t *testing.T) {
	f := newDigestFixture(t)
	for i, img := range []string{"a:1", "b:1", "c:1"} {
		vulns := []seedVuln{{"CVE-H" + img, "p", "high", ""}}
		for j := 0; j < i; j++ {
			vulns = append(vulns, seedVuln{"CVE-C" + img + string(rune('a'+j)), "p", "critical", ""})
		}
		seedScan(t, f.db, "s"+img, img, "env-a", f.now, vulns...)
	}
	in := validDigest()
	d, err := f.store.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	d.TopN = 2
	c, err := f.svc.BuildDigest(context.Background(), *d, f.now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TopImages) != 2 || c.TopImages[0].Image != "c:1" || c.TopImages[1].Image != "b:1" {
		t.Fatalf("top images = %+v, want c:1 then b:1", c.TopImages)
	}
}
