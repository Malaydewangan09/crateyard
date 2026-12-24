---
title: Snapshots
description: Save all of Docker, VM memory included, and restore it in about 2 seconds.
---

A snapshot saves all of Docker at one moment: images, containers, volumes and the VM's memory. Restoring one takes about 2 seconds, and running containers carry on from where they were. A dropped table or a bad migration is one command from undone.

```sh
crateyardd snapshot save "before migration"     # about 3 s, the VM pauses meanwhile
crateyardd snapshot list
crateyardd snapshot restore "before migration"  # or an id, or latest
crateyardd snapshot rm latest
```

The app's **Snapshots** page does the same.

## What a snapshot costs

Disks are APFS clones, so a snapshot costs only what changed since it was taken, plus the memory file. That is about 200 MB for a small setup. Three snapshots of a Postgres setup used 626 MB of real disk in testing.

## What is not in a snapshot

Folders mounted from your Mac, such as `-v ~/code/app:/app`, are not part of a snapshot. After a restore, Crateyard restarts the containers that mount one, so they see the files as they are now. Containers that keep data in Docker volumes keep running from memory.

## When a restore boots instead

Saved memory restores only into identical virtual hardware. If a Crateyard update changed the VM, the restore boots from the snapshot's disks instead: data is kept, running processes start fresh. A snapshot taken before a VM update cannot be restored, so delete it and take a new one.
