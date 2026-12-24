---
title: Uninstall
description: Remove Crateyard, its VM and its docker context.
---

Quit Crateyard from the menu bar first. Quitting switches the docker CLI back to the context you had before.

## Remove the app

```sh
rm -rf /Applications/Crateyard.app
```

## Remove the VM, images, volumes and snapshots

Everything Crateyard stores lives in one folder. This deletes all your images, containers, volumes and snapshots in it.

```sh
rm -rf ~/.crateyard
```

## Remove the docker context

```sh
docker context rm crateyard
```

If you linked the command line tool, remove that too:

```sh
sudo rm /usr/local/bin/crateyardd
```
