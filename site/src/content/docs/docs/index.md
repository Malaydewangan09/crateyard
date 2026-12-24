---
title: Install
description: Install Crateyard on an Apple silicon Mac and run your first container.
---

Crateyard needs an Apple silicon Mac, macOS 14 or later, and the `docker` command. Crateyard runs the engine, not the CLI.

## Get the docker CLI

If you have Docker Desktop, you already have it. Otherwise, or if you removed Docker Desktop (its `docker` goes with it), install it from Homebrew:

```sh
brew install docker docker-compose
```

Homebrew then prints one line to add to `~/.docker/config.json` so that `docker compose` finds the plugin. Add it.

## Install Crateyard

```sh
curl -fsSL https://raw.githubusercontent.com/Malaydewangan09/crateyard/main/install.sh | sh
open -a Crateyard
```

The script downloads `Crateyard.zip` from the latest release, checks it against the published SHA-256, and copies Crateyard.app to `/Applications`. With the GitHub CLI logged in, it also checks that the zip was built by the repository's release workflow. It is about 50 lines, so read it first.

On first launch Crateyard builds the VM. That downloads about 200 MB from Alpine Linux and takes a few minutes. Then press **Start**.

## Run something

```sh
docker run --rm hello-world
```

Crateyard switches the docker CLI to its `crateyard` context while it runs, and back to the context you had when you quit.

## The DMG

There is also a `Crateyard.dmg` on the [releases page](https://github.com/Malaydewangan09/crateyard/releases). Crateyard is not notarized by Apple, so a downloaded DMG opens only after **System Settings > Privacy & Security > Open Anyway**.

## The command line

Snapshot and branch commands use `crateyardd`, which ships inside the app. Put it on your path once:

```sh
sudo ln -s /Applications/Crateyard.app/Contents/MacOS/crateyardd /usr/local/bin/crateyardd
```
