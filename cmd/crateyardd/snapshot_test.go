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
