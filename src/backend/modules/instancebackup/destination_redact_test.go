// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// errLeakyUpload is what an S3 or WebDAV client can return: the request URL with basic-auth
// credentials and secrets in the query string.
var errLeakyUpload = errors.New(`uploading: put "https://backup:hunter2pass@nas.example/mcharbor-instance/x.mchx?token=s3cr3ttokenvalue&access_key=AKIAEXAMPLEKEY99": 403 Forbidden`)

var leakedSecrets = []string{"hunter2pass", "s3cr3ttokenvalue", "AKIAEXAMPLEKEY99"}

func assertNoLeak(t *testing.T, where, text string) {
	t.Helper()
	for _, s := range leakedSecrets {
		if strings.Contains(text, s) {
			t.Fatalf("%s carries a secret from the upload error: %q", where, text)
		}
	}
}

// TestUploadErrorsAreRedactedWhereTheyAreStored: a refused upload's error is stored on the destination
// row (shown in the export list, the pre-switch copy result, the switch job and its audit) only after
// core/redact cut its credentials; the refusal itself and the host stay readable.
func TestUploadErrorsAreRedactedWhereTheyAreStored(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	seedLocation(t, svc, "loc-nas", "Office NAS")
	sc, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "nightly", Cron: "0 3 * * *", Enabled: true, Passphrase: "long enough passphrase",
		LocationIDs: []string{"loc-nas"}, RetentionCount: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	up := &fakeUploader{failWith: errLeakyUpload}

	svc.RunSchedule(ctx, *sc, up)
	page, _, err := svc.List(ctx, 1, 25)
	if err != nil || len(page) != 1 {
		t.Fatalf("exports %d, %v", len(page), err)
	}
	scheduled := waitForDestinations(t, svc, page[0].ID, 1)
	for _, d := range scheduled.Destinations {
		if d.Error == "" || !strings.Contains(d.Error, "403 Forbidden") || !strings.Contains(d.Error, "nas.example") {
			t.Fatalf("the scheduled run's refusal lost its readable part: %q", d.Error)
		}
		assertNoLeak(t, "the scheduled run's destination row", d.Error)
	}
	if s, err := svc.Schedule(ctx, sc.ID); err != nil {
		t.Fatal(err)
	} else {
		assertNoLeak(t, "the schedule's last error", s.LastError)
	}

	p := NewPreUpgrade(svc, up)
	b, err := p.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatal(err)
	}
	b = p.CopyUpgradeBackup(ctx, b)
	if len(b.Copies) != 1 || b.Copies[0].OK {
		t.Fatalf("copies %+v", b.Copies)
	}
	assertNoLeak(t, "the pre-switch copy result", b.Copies[0].Error)
}

// TestPresignedURLQueryIsCut: a presigned S3 URL carries its signature in query parameters with no
// credential word in the name, so the whole query string is cut; the host, path and status stay.
func TestPresignedURLQueryIsCut(t *testing.T) {
	in := `uploading: put "https://bucket.s3.eu-west-1.amazonaws.com/mcharbor-instance/x.mchx?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=AKIAPRESIGNED%2F20261218&X-Amz-Signature=9f8e7d6c5b4a39281706f5e4d3c2b1a0&sig=azuresigvalue123": 403 Forbidden`
	got := redactUploadError(in)
	for _, secret := range []string{"9f8e7d6c5b4a39281706f5e4d3c2b1a0", "azuresigvalue123", "AKIAPRESIGNED", "X-Amz-Signature"} {
		if strings.Contains(got, secret) {
			t.Fatalf("the stored error carries %q: %s", secret, got)
		}
	}
	for _, keep := range []string{"bucket.s3.eu-west-1.amazonaws.com/mcharbor-instance/x.mchx?[REDACTED]", "403 Forbidden"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("the stored error lost %q: %s", keep, got)
		}
	}
}
