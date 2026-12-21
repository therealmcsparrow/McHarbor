// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"
	"testing"
	"time"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// fakeKeyReader answers the api_keys contract from a fixed list, so these tests do not link the
// module that owns the table.
type fakeKeyReader struct {
	keys []apikeysc.KeyInfo
}

func (f fakeKeyReader) ActiveByAge(context.Context) ([]apikeysc.KeyInfo, error) { return f.keys, nil }

func (f fakeKeyReader) ActiveExpiringAfter(context.Context, time.Time) ([]apikeysc.KeyInfo, error) {
	return f.keys, nil
}

func TestAPIKeyRotationConditions(t *testing.T) {
	now := time.Now().UTC()
	stamp := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	setAPIKeyReader(fakeKeyReader{keys: []apikeysc.KeyInfo{
		{ID: "old", Name: "old key", Owner: "owner", CreatedAt: stamp(-100 * 24 * time.Hour)},
		{ID: "exp", Name: "expiring", Owner: "owner", CreatedAt: stamp(-time.Hour), ExpiresAt: stamp(3*24*time.Hour + time.Hour)},
		{ID: "past", Name: "expired", Owner: "owner", CreatedAt: stamp(-time.Hour), ExpiresAt: stamp(-time.Hour)},
	}})
	t.Cleanup(func() { setAPIKeyReader(nil) })
	src := &platformSource{db: new(sql.DB)}
	eval := func(key string) map[string]alerting.AlertObservation {
		t.Helper()
		obs, err := src.Evaluate(context.Background(), alerting.EvaluateRequest{ConditionKey: key})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]alerting.AlertObservation{}
		for _, o := range obs {
			out[o.SubjectID] = o
		}
		return out
	}
	ages := eval(conditionAPIKeyRotationDue)
	if ages["old"].Value != 100 || len(ages) != 3 || ages["old"].Context["owner"] != "owner" {
		t.Fatalf("ages: %+v", ages)
	}
	expiring := eval(conditionAPIKeyExpiring)
	if len(expiring) != 1 || expiring["exp"].Value != 3 {
		t.Fatalf("an already-expired key must not count as expiring: %+v", expiring)
	}
}

// TestAPIKeyConditionsReportNothingWithoutTheAPIKeysModule: the reader is optional, and without
// it the two conditions are quiet rather than an error.
func TestAPIKeyConditionsReportNothingWithoutTheAPIKeysModule(t *testing.T) {
	setAPIKeyReader(nil)
	for _, condition := range []string{conditionAPIKeyRotationDue, conditionAPIKeyExpiring} {
		obs, err := (&platformSource{db: new(sql.DB)}).Evaluate(context.Background(), alerting.EvaluateRequest{ConditionKey: condition})
		if err != nil || len(obs) != 0 {
			t.Errorf("%s = %+v, %v; want nothing", condition, obs, err)
		}
	}
}
