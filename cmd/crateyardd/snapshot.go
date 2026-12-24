package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Code-Hex/vz/v3"
)

// A snapshot is all of Docker at one moment: APFS clones of both disks, which cost no space until the live disks change,
// and the VM's memory when it was running, so containers carry on mid-flight after a restore.
const (
	snapshotMemory   = "memory.vzvmsave"
	snapshotInfoFile = "snapshot.json"
	// clockVsockPort is where the guest takes the time after a restore, since its clock resumes at the snapshot's moment.
	clockVsockPort  = 2378
	maxSnapshotName = 60
)

var (
	snapshotIDPattern   = regexp.MustCompile(`^\d{8}-\d{6}$`)
	errSnapshotNotFound = errors.New("there is no such snapshot")
	diskNames           = []string{"root.img", "data.img"}
)

type snapshotInfo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"createdAt"`
	HasMemory   bool      `json:"hasMemory"`
	MemoryBytes int64     `json:"memoryBytes"`
	// Root is the rootMarker of the system disk inside. Restoring an older one would undo a VM update.
	Root string `json:"root"`
	// Branch is set on the snapshots taken when leaving a git branch: the repository's path and the branch name.
	Branch *branchKey `json:"branch,omitempty"`
}

func (e *engine) snapshotsDir() string { return filepath.Join(e.dir, "snapshots") }

// snapshots lists the saved snapshots, newest first.
func (e *engine) snapshots() ([]snapshotInfo, error) {
	entries, err := os.ReadDir(e.snapshotsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []snapshotInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	list := []snapshotInfo{}
	for _, en := range entries {
		// A snapshot still being written has no info file yet, so it is not listed.
		if s, err := readSnapshot(filepath.Join(e.snapshotsDir(), en.Name())); err == nil {
			list = append(list, s)
		}
	}
	slices.SortFunc(list, func(a, b snapshotInfo) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return list, nil
}

func readSnapshot(dir string) (snapshotInfo, error) {
	var s snapshotInfo
	b, err := os.ReadFile(filepath.Join(dir, snapshotInfoFile))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func validSnapshotName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) > maxSnapshotName {
		return "", fmt.Errorf("a snapshot name can be at most %d characters", maxSnapshotName)
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", errors.New("a snapshot name cannot contain control characters")
	}
	return name, nil
}

// snapshot saves Docker as it is now. A running VM pauses while its memory is written, a few seconds per GB in use.
func (e *engine) snapshot(name string) (snapshotInfo, error) {
	name, err := validSnapshotName(name)
	if err != nil {
		return snapshotInfo{}, err
	}
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	return e.snapshotLocked(name, nil)
}

// snapshotLocked is snapshot for a caller that holds e.lifecycle.
func (e *engine) snapshotLocked(name string, branch *branchKey) (snapshotInfo, error) {
	if err := os.MkdirAll(e.snapshotsDir(), 0o700); err != nil {
		return snapshotInfo{}, err
	}
	var s snapshotInfo
	var dir string
	// IDs have one-second resolution, so a second snapshot within the same second waits for the next one.
	for attempt := 0; ; attempt++ {
		now := time.Now()
		s = snapshotInfo{ID: now.Format("20060102-150405"), Name: name, CreatedAt: now.Truncate(time.Second), Root: rootMarker, Branch: branch}
		dir = filepath.Join(e.snapshotsDir(), s.ID)
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || attempt == 1 {
			return s, err
		}
		time.Sleep(time.Until(now.Truncate(time.Second).Add(time.Second)))
	}
	err := e.saveInto(dir, &s)
	if err == nil {
		var b []byte
		if b, err = json.Marshal(s); err == nil {
			err = os.WriteFile(filepath.Join(dir, snapshotInfoFile), b, 0o600)
		}
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return s, err
	}
	fmt.Printf("snapshot %s taken\n", s.ID)
	return s, nil
}

func (e *engine) saveInto(dir string, s *snapshotInfo) (err error) {
	vm := e.current()
	if vm == nil {
		// A sleeping VM shut down cleanly, so the disks hold everything.
		return cloneDisks(e.dir, dir, "")
	}
	e.inSnapshot.Lock()
	defer e.inSnapshot.Unlock()
	if err := vm.Pause(); err != nil {
		return fmt.Errorf("pause the VM: %w", err)
	}
	defer func() {
		if rerr := vm.Resume(); rerr != nil {
			err = errors.Join(err, fmt.Errorf("resume the VM: %w", rerr))
		}
	}()
	mem := filepath.Join(dir, snapshotMemory)
	if err := vm.SaveMachineStateToPath(mem); err != nil {
		return fmt.Errorf("save the VM's memory: %w", err)
	}
	// Cloned while still paused, so the disks match the memory to the last write.
	if err := cloneDisks(e.dir, dir, ""); err != nil {
		return err
	}
	if fi, err := os.Stat(mem); err == nil {
		s.MemoryBytes = fi.Size()
	}
	s.HasMemory = true
	return nil
}

// restore puts Docker back as it was in the snapshot. Images, containers and volumes changed since are lost.
func (e *engine) restore(id string) error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	return e.restoreLocked(id)
}

// restoreLocked is restore for a caller that holds e.lifecycle.
func (e *engine) restoreLocked(id string) error {
	if !snapshotIDPattern.MatchString(id) {
		return errSnapshotNotFound
	}
	dir := filepath.Join(e.snapshotsDir(), id)
	s, err := readSnapshot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return errSnapshotNotFound
	}
	if err != nil {
		return err
	}
	if s.Root != rootMarker {
		return errors.New("this snapshot was taken before Crateyard updated its VM, and restoring it would undo the update. Delete it and take a new one")
	}
	if e.isClosed {
		return errors.New("crateyard is shutting down")
	}
	started := time.Now()
	e.inSnapshot.Lock()
	defer e.inSnapshot.Unlock()
	e.status.update(func(st *statusData) { st.State = stateStarting })
	if vm, stopped, cancel := e.detach(); vm != nil {
		cancel()
		// Its state is about to be replaced, so there is nothing to shut down gently.
		if err := vm.Stop(); err != nil {
			err = errors.Join(err, shutdown(vm, stopped))
			e.status.update(func(st *statusData) { st.State, st.LastError = stateSleeping, err.Error() })
			return fmt.Errorf("stop the VM: %w", err)
		}
		<-stopped
	}
	if err := cloneDisks(dir, e.dir, ".restoring"); err != nil {
		e.status.update(func(st *statusData) { st.State, st.LastError = stateSleeping, err.Error() })
		return err
	}
	fmt.Printf("snapshot %s restored to disk\n", id)
	if s.HasMemory {
		vm, stopped, ping, err := e.resumeFrom(filepath.Join(dir, snapshotMemory))
		if err == nil {
			fmt.Printf("docker resumed from snapshot %s in %.2fs\n", id, time.Since(started).Seconds())
			e.attach(vm, stopped, ping, started)
			dial := func() (net.Conn, error) { return dialVsock(vm, dockerVsockPort) }
			names, err := remountMacFolders(dial, e.spec.share)
			if err != nil {
				fmt.Fprintln(os.Stderr, "crateyardd: restarting containers that mount Mac folders:", err)
			} else if len(names) > 0 {
				fmt.Printf("restarted %s so their Mac folders mount again\n", strings.Join(names, ", "))
			}
			return nil
		}
		// The memory fits only identical virtual hardware, which a Crateyard update or a Rosetta change can alter. The disks still hold the data.
		fmt.Fprintln(os.Stderr, "crateyardd: booting from the snapshot's disks, its memory did not restore:", err)
	}
	e.wakeErr = nil
	return e.wakeLocked()
}

// resumeFrom builds a VM, loads saved memory into it and waits for dockerd, which was already running.
func (e *engine) resumeFrom(mem string) (*vz.VirtualMachine, chan error, http.Header, error) {
	vm, err := newMachine(e.spec)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := vm.RestoreMachineStateFromURL(mem); err != nil {
		return nil, nil, nil, fmt.Errorf("load the VM's memory: %w", err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- waitStopped(vm) }()
	if err := vm.Resume(); err != nil {
		_ = vm.Stop()
		return nil, nil, nil, fmt.Errorf("resume the VM: %w", err)
	}
	dial := func() (net.Conn, error) { return dialVsock(vm, dockerVsockPort) }
	ping, err := waitForDocker(dial, 15*time.Second)
	if err == nil {
		err = setGuestClock(vm)
	}
	if err != nil {
		_ = shutdown(vm, stopped)
		return nil, nil, nil, err
	}
	return vm, stopped, ping, nil
}

// setGuestClock sends the Mac's time to the guest, whose clock otherwise resumes at the moment of the snapshot.
func setGuestClock(vm *vz.VirtualMachine) error {
	conn, err := dialVsock(vm, clockVsockPort)
	if err != nil {
		return fmt.Errorf("set the VM's clock: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(conn, "%d\n", time.Now().Unix()); err != nil {
		return fmt.Errorf("set the VM's clock: %w", err)
	}
	// The guest closes the connection once the clock is set.
	_, _ = conn.Read(make([]byte, 256))
	return nil
}

func (e *engine) deleteSnapshot(id string) error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	return e.deleteLocked(id)
}

func (e *engine) deleteLocked(id string) error {
	if !snapshotIDPattern.MatchString(id) {
		return errSnapshotNotFound
	}
	dir := filepath.Join(e.snapshotsDir(), id)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return errSnapshotNotFound
	}
	return os.RemoveAll(dir)
}

// cloneDisks makes APFS clones of both disks from one directory in another. With a suffix, both clones land under
// temporary names first and are then renamed over the targets, so a failed clone never leaves a mismatched pair.
func cloneDisks(from, to, suffix string) error {
	for _, name := range diskNames {
		tmp := filepath.Join(to, name) + suffix
		_ = os.Remove(tmp)
		// cp -c clones with clonefile(2) and fails rather than copying 64 GB when the volume is not APFS.
		if out, err := exec.Command("/bin/cp", "-c", filepath.Join(from, name), tmp).CombinedOutput(); err != nil {
			for _, n := range diskNames {
				_ = os.Remove(filepath.Join(to, n) + suffix)
			}
			return fmt.Errorf("clone %s: %v: %s", name, err, strings.TrimSpace(string(out)))
		}
	}
	if suffix == "" {
		return nil
	}
	for _, name := range diskNames {
		if err := os.Rename(filepath.Join(to, name)+suffix, filepath.Join(to, name)); err != nil {
			return err
		}
	}
	return nil
}

type containerSummary struct {
	ID     string   `json:"Id"`
	Names  []string `json:"Names"`
	Mounts []struct {
		Type   string `json:"Type"`
		Source string `json:"Source"`
	} `json:"Mounts"`
}

// remountMacFolders restarts the running containers that mount a folder from the Mac. Their mounts still point at the
// file share the restored memory remembers, which the new VM no longer serves, so files there look missing until a restart.
func remountMacFolders(dial func() (net.Conn, error), share string) ([]string, error) {
	client := dockerHTTP(dial, 30*time.Second)
	resp, err := client.Get("http://docker/containers/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker answered %s", resp.Status)
	}
	var list []containerSummary
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	var names []string
	var errs []error
	for _, c := range macMounted(list, share) {
		r, err := client.Post("http://docker/containers/"+c.ID+"/restart?t=5", "", nil)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNoContent {
			errs = append(errs, fmt.Errorf("restart %s: docker answered %s", c.ID, r.Status))
			continue
		}
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		names = append(names, name)
	}
	return names, errors.Join(errs...)
}

// macMounted picks the containers with a bind mount at or under share, the Mac folder the VM sees.
func macMounted(list []containerSummary, share string) []containerSummary {
	var picked []containerSummary
	for _, c := range list {
		for _, m := range c.Mounts {
			if m.Type == "bind" && (m.Source == share || strings.HasPrefix(m.Source, share+"/")) {
				picked = append(picked, c)
				break
			}
		}
	}
	return picked
}
