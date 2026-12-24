package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func TestBranchSnapshotsMatchRepoAndBranch(t *testing.T) {
	list := []snapshotInfo{
		{ID: "a", Branch: &branchKey{"/r/app", "main"}},
		{ID: "b", Branch: &branchKey{"/r/other", "main"}},
		{ID: "c", Branch: &branchKey{"/r/app", "main-2"}},
		{ID: "d", Name: "main"},
		{ID: "e", Branch: &branchKey{"/r/app", "main"}},
	}
	got := branchSnapshots(list, branchKey{"/r/app", "main"})
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "e" {
		t.Fatalf("picked %v, want a then e", got)
	}
}

func TestInstallHookLeavesSomeoneElsesHookAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks", "post-checkout")
	if err := installHook(path, "/Apps/it's here/crateyardd"); err != nil {
		t.Fatal(err)
	}
	if err := installHook(path, "/new/crateyardd"); err != nil {
		t.Fatalf("reinstalling over our own hook: %v", err)
	}
	if err := removeHook(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nnpm run lint\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if installHook(path, "/x") == nil || removeHook(path) == nil {
		t.Fatal("replaced or removed a hook Crateyard did not write")
	}
	if b, _ := os.ReadFile(path); string(b) != "#!/bin/sh\nnpm run lint\n" {
		t.Fatalf("the other hook changed: %q", b)
	}
}
