package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// branchKey names one git branch of one repository. Repo is the absolute path of the work tree.
type branchKey struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
}

func (k branchKey) valid() error {
	if !filepath.IsAbs(k.Repo) {
		return errors.New("the repository path must be absolute")
	}
	if k.Branch == "" || len(k.Branch) > 255 || strings.ContainsFunc(k.Branch, unicode.IsControl) {
		return fmt.Errorf("%q is not a branch name", k.Branch)
	}
	return nil
}

type branchSwitch struct {
	Saved snapshotInfo `json:"saved"`
	// Restored is the snapshot the new branch came back to, or nil when the branch had none and keeps Docker as it was.
	Restored *snapshotInfo `json:"restored,omitempty"`
}

// switchBranch saves Docker as the snapshot of the branch being left, replacing that branch's older one, and then
// restores the snapshot of the branch being entered, if it has one.
func (e *engine) switchBranch(repo, from, to string) (branchSwitch, error) {
	var res branchSwitch
	leaving, entering := branchKey{repo, from}, branchKey{repo, to}
	if err := errors.Join(leaving.valid(), entering.valid()); err != nil {
		return res, err
	}
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	list, err := e.snapshots()
	if err != nil {
		return res, err
	}
	if res.Saved, err = e.snapshotLocked(branchSnapshotName(leaving), &leaving); err != nil {
		return res, fmt.Errorf("save %s: %w", from, err)
	}
	for _, old := range branchSnapshots(list, leaving) {
		if err := e.deleteLocked(old.ID); err != nil {
			fmt.Fprintln(os.Stderr, "crateyardd: deleting an older snapshot of", from+":", err)
		}
	}
	if target := branchSnapshots(list, entering); len(target) > 0 {
		if err := e.restoreLocked(target[0].ID); err != nil {
			return res, fmt.Errorf("restore %s: %w", to, err)
		}
		res.Restored = &target[0]
	}
	return res, nil
}

func branchSnapshotName(k branchKey) string {
	name := []rune(k.Branch + " in " + filepath.Base(k.Repo))
	if len(name) > maxSnapshotName {
		name = name[:maxSnapshotName]
	}
	return string(name)
}

// branchSnapshots picks the snapshots of one branch from a list, keeping its order.
func branchSnapshots(list []snapshotInfo, k branchKey) []snapshotInfo {
	var picked []snapshotInfo
	for _, s := range list {
		if s.Branch != nil && *s.Branch == k {
			picked = append(picked, s)
		}
	}
	return picked
}

const hookMarker = "# crateyard: one Docker snapshot per branch"

const branchUsage = `usage, inside a git repository:
  crateyardd branch on    keep one Docker snapshot per branch, switched on git checkout
  crateyardd branch off   stop doing that, snapshots already taken are kept`

func branchCommand(dir string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(branchUsage)
	}
	switch args[0] {
	case "on", "off":
		hook, err := gitOutput("rev-parse", "--path-format=absolute", "--git-path", "hooks/post-checkout")
		if err != nil {
			return err
		}
		if args[0] == "off" {
			if err := removeHook(hook); err != nil {
				return err
			}
			fmt.Fprintln(out, "off: git checkout no longer switches Docker")
			return nil
		}
		exe, err := os.Executable()
		if err == nil {
			exe, err = filepath.EvalSymlinks(exe)
		}
		if err != nil {
			return err
		}
		if err := installHook(hook, exe); err != nil {
			return err
		}
		fmt.Fprintln(out, "on: each git checkout here saves Docker for the branch you leave and brings back the one you enter")
		return nil
	case "switch":
		// Called by the post-checkout hook with the branch left and the branch entered.
		if len(args) != 3 {
			return errors.New("usage: crateyardd branch switch <from> <to>")
		}
		repo, err := gitOutput("rev-parse", "--show-toplevel")
		if err != nil {
			return err
		}
		body, _ := json.Marshal(map[string]string{"repo": repo, "from": args[1], "to": args[2]})
		started := time.Now()
		var res branchSwitch
		if err := controlClient(filepath.Join(dir, "crateyardd.sock")).call(http.MethodPost, "/branches/switch", body, &res); err != nil {
			return err
		}
		if res.Restored != nil {
			fmt.Fprintf(out, "crateyard: saved Docker for %s, back to %s as of %s (%.1fs)\n", args[1], args[2], res.Restored.CreatedAt.Local().Format("Jan 2 15:04"), time.Since(started).Seconds())
		} else {
			fmt.Fprintf(out, "crateyard: saved Docker for %s, %s has no snapshot yet so it starts from here (%.1fs)\n", args[1], args[2], time.Since(started).Seconds())
		}
		return nil
	default:
		return fmt.Errorf("unknown branch command %q\n%s", args[0], branchUsage)
	}
}

func gitOutput(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// hookScript runs after every checkout. It skips file checkouts and detached HEADs, and never fails the checkout.
func hookScript(exe string) string {
	return "#!/bin/sh\n" + hookMarker + "\n" +
		`[ "$3" = 1 ] || exit 0
to=$(git symbolic-ref -q --short HEAD) || exit 0
from=$(git rev-parse -q --symbolic-full-name @{-1} 2>/dev/null) || exit 0
case "$from" in refs/heads/*) from=${from#refs/heads/} ;; *) exit 0 ;; esac
[ "$from" = "$to" ] && exit 0
` + shellQuote(exe) + ` branch switch "$from" "$to" || true
`
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// installHook writes the post-checkout hook, refusing to replace one that Crateyard did not write.
func installHook(path, exe string) error {
	if b, err := os.ReadFile(path); err == nil && !strings.Contains(string(b), hookMarker) {
		return fmt.Errorf("%s already exists and Crateyard did not write it. Add this line to it instead: %s branch switch \"$from\" \"$to\"", path, shellQuote(exe))
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(hookScript(exe)), 0o755)
}

func removeHook(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), hookMarker) {
		return fmt.Errorf("%s was not written by Crateyard, so it is left alone", path)
	}
	return os.Remove(path)
}
