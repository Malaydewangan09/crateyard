package main

import (
	"encoding/json"
	"testing"
)

func TestMacMountedPicksOnlyBindMountsFromTheShare(t *testing.T) {
	var list []containerSummary
	if err := json.Unmarshal([]byte(`[
		{"Id":"app","Mounts":[{"Type":"bind","Source":"/Users/me/code"}]},
		{"Id":"root","Mounts":[{"Type":"bind","Source":"/Users"}]},
		{"Id":"db","Mounts":[{"Type":"volume","Source":"/var/lib/docker/volumes/pg/_data"}]},
		{"Id":"lookalike","Mounts":[{"Type":"bind","Source":"/Usersdata/x"}]},
		{"Id":"guest","Mounts":[{"Type":"bind","Source":"/etc/hosts"}]},
		{"Id":"none"}
	]`), &list); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range macMounted(list, "/Users") {
		got = append(got, c.ID)
	}
	if len(got) != 2 || got[0] != "app" || got[1] != "root" {
		t.Fatalf("picked %v, want [app root]", got)
	}
}

func TestPickSnapshot(t *testing.T) {
	list := []snapshotInfo{
		{ID: "20261224-120000", Name: "dup"},
		{ID: "20261224-110000", Name: "before migration"},
		{ID: "20261224-100000", Name: "dup"},
	}
	for _, tc := range []struct{ which, want string }{
		{"latest", "20261224-120000"},
		{"20261224-100000", "20261224-100000"},
		{"before migration", "20261224-110000"},
	} {
		if s, err := pickSnapshot(list, tc.which); err != nil || s.ID != tc.want {
			t.Errorf("pickSnapshot(%q) = %q, %v, want %q", tc.which, s.ID, err, tc.want)
		}
	}
	for _, which := range []string{"dup", "nope", ""} {
		if _, err := pickSnapshot(list, which); err == nil {
			t.Errorf("pickSnapshot(%q) picked one, want an error", which)
		}
	}
	if _, err := pickSnapshot(nil, "latest"); err == nil {
		t.Error("pickSnapshot on no snapshots picked one, want an error")
	}
}
