package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestGoldenSnapshot(t *testing.T) {
	p, s, _ := samplePlan(t)
	digest := strings.Repeat("a", 64)
	p.Builds[digest] = stagedBuild{Digest: digest, Version: 7, Package: "tv.vanilla.live"}
	p.Golden = &goldenSpec{Key: "v1", Reference: "pilot", Digest: digest, Version: 7, Launcher: strings.Repeat("b", 64), Theme: defaultSlate(), Tiles: []string{"tumbletv"}}
	s.ChanMesh.SharedDeviceName = "test-room"
	s.DeviceCredentials = map[string]DeviceCredential{"test-room": {Password: "fixture-only"}}
	r := goldenRequest{Revision: s.UpdatedAt, Key: "v1", Boxes: []string{"two", "one"}, HomeRows: []string{"one"}}
	now := time.Now()
	j, err := goldenPlan(&p, r, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if !j.Canary || !j.Guard || !j.Independent || j.Targets[0].ID != "two" || j.Targets[0].HomeRow || !j.Targets[1].HomeRow {
		t.Fatal("scope changed")
	}
	raw, _ := json.Marshal(j.Golden)
	if strings.Contains(string(raw), "fixture-only") || strings.Contains(string(raw), "test-room") {
		t.Fatal("login escaped into baseline")
	}
	for _, bad := range []goldenRequest{{Key: "v1", Revision: 42, Boxes: []string{"one"}, HomeRows: []string{"two"}}, {Key: "v2", Boxes: r.Boxes, Revision: 42}, {Key: "v1", Boxes: r.Boxes, Revision: 43}, {Key: "v1", Boxes: []string{"one", "one"}, Revision: 42}} {
		if _, e := goldenPlan(&p, bad, s, now); e == nil {
			t.Fatal("accepted invalid plan")
		}
	}
	p.Golden = &goldenSpec{Key: "new"}
	p.Jobs = []fleetJob{j}
	if p.Jobs[0].Golden.Key != "v1" {
		t.Fatal("job followed moving reference")
	}
	complete(&p.Jobs[0], 0, "done", "ok", now)
	if p.Jobs[0].Status != "review" {
		t.Fatal("missing pilot approval")
	}
	p.Jobs[0].Status = "running"
	p.Jobs[0].Targets[1].State = "running"
	if e := recoverPlans(&p); e != nil || p.Jobs[0].Status != "interrupted" {
		t.Fatal("unsafe automatic retry after interrupted import")
	}
}
