package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

const snapshotUsage = `usage:
  crateyardd snapshot save [name]       save all of Docker as it is now
  crateyardd snapshot list              list snapshots, newest first
  crateyardd snapshot restore <which>   go back to a snapshot: its id, its name or "latest"
  crateyardd snapshot rm <which>        delete a snapshot`

// snapshotCommand runs one snapshot subcommand against the crateyardd that is running.
func snapshotCommand(dir string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(snapshotUsage)
	}
	c := controlClient(filepath.Join(dir, "crateyardd.sock"))
	switch args[0] {
	case "save":
		if len(args) > 2 {
			return errors.New(`quote a name with spaces: crateyardd snapshot save "before migration"`)
		}
		name := ""
		if len(args) == 2 {
			name = args[1]
		}
		body, _ := json.Marshal(map[string]string{"name": name})
		started := time.Now()
		var s snapshotInfo
		if err := c.call(http.MethodPost, "/snapshots", body, &s); err != nil {
			return err
		}
		fmt.Fprintf(out, "saved %s in %.1fs\n", s.label(), time.Since(started).Seconds())
		return nil
	case "list", "ls":
		list, err := c.list()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Fprintln(out, "no snapshots yet, save one with: crateyardd snapshot save")
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tTAKEN\tMEMORY")
		for _, s := range list {
			mem := "no, VM was asleep"
			if s.HasMemory {
				mem = fmt.Sprintf("%d MB", s.MemoryBytes>>20)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.ID, s.Name, s.CreatedAt.Local().Format("Jan 2 15:04"), mem)
		}
		return tw.Flush()
	case "restore", "rm":
		if len(args) != 2 {
			return errors.New(snapshotUsage)
		}
		list, err := c.list()
		if err != nil {
			return err
		}
		s, err := pickSnapshot(list, args[1])
		if err != nil {
			return err
		}
		started := time.Now()
		if args[0] == "rm" {
			if err := c.call(http.MethodDelete, "/snapshots/"+s.ID, nil, nil); err != nil {
				return err
			}
			fmt.Fprintf(out, "deleted %s\n", s.label())
			return nil
		}
		if err := c.call(http.MethodPost, "/snapshots/"+s.ID+"/restore", nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(out, "back to %s in %.1fs\n", s.label(), time.Since(started).Seconds())
		return nil
	default:
		return fmt.Errorf("unknown snapshot command %q\n%s", args[0], snapshotUsage)
	}
}

func (s snapshotInfo) label() string {
	if s.Name == "" {
		return s.ID
	}
	return fmt.Sprintf("%s (%s)", s.ID, s.Name)
}

// pickSnapshot finds the snapshot a user means by an id, "latest" or a name. list is newest first.
func pickSnapshot(list []snapshotInfo, which string) (snapshotInfo, error) {
	if len(list) == 0 {
		return snapshotInfo{}, errors.New("there are no snapshots, save one with: crateyardd snapshot save")
	}
	if which == "latest" {
		return list[0], nil
	}
	var named []snapshotInfo
	for _, s := range list {
		if s.ID == which {
			return s, nil
		}
		if s.Name == which {
			named = append(named, s)
		}
	}
	switch len(named) {
	case 0:
		return snapshotInfo{}, fmt.Errorf("no snapshot has the id or name %q, see: crateyardd snapshot list", which)
	case 1:
		return named[0], nil
	default:
		ids := make([]string, len(named))
		for i, s := range named {
			ids[i] = s.ID
		}
		return snapshotInfo{}, fmt.Errorf("%d snapshots are named %q, pick one by id: %s", len(named), which, strings.Join(ids, ", "))
	}
}

type control struct{ http *http.Client }

func controlClient(socket string) control {
	return control{&http.Client{
		// Saving memory takes a few seconds per GB in use.
		Timeout: 5 * time.Minute,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}},
	}}
}

func (c control) list() ([]snapshotInfo, error) {
	var resp struct {
		Snapshots []snapshotInfo `json:"snapshots"`
	}
	err := c.call(http.MethodGet, "/snapshots", nil, &resp)
	return resp.Snapshots, err
}

// call sends one request and decodes a JSON answer into into, which may be nil.
func (c control) call(method, path string, body []byte, into any) error {
	req, err := http.NewRequest(method, "http://crateyardd"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("crateyard is not running, start it first: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		if json.NewDecoder(resp.Body).Decode(&e) == nil && e.Message != "" {
			return errors.New(e.Message)
		}
		return fmt.Errorf("crateyardd answered %s", resp.Status)
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(into)
}
