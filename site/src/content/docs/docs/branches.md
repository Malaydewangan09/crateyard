---
title: One snapshot per branch
description: Keep a separate Docker state for each git branch, swapped on checkout.
---

```sh
cd ~/code/shop
crateyardd branch on    # adds a post-checkout hook to this repository
git checkout feature    # saves Docker for main, restores feature's snapshot if it has one
crateyardd branch off   # removes the hook, snapshots already taken are kept
```

## What happens on checkout

1. Crateyard saves Docker as the snapshot of the branch you leave, replacing that branch's older one.
2. If the branch you enter has a snapshot, Crateyard restores it. If not, the branch starts from the state you left.

A checkout takes about 5 seconds longer: a save, then a restore. Docker commands sent during a switch wait for it to finish.

## Things to know

- Docker is one engine for all your projects, so a switch in one repository swaps every project's containers.
- Checkouts of single files and detached HEADs are skipped.
- `branch on` never replaces a `post-checkout` hook it did not write. It tells you the line to add instead.
- Branch snapshots show in `crateyardd snapshot list` as `<branch> in <repository>`.
