---
title: Build from source
description: Build Crateyard.app or run the engine alone, without the app.
---

You need Go and the Xcode command line tools.

## The app

```sh
git clone https://github.com/Malaydewangan09/crateyard && cd crateyard
./app/scripts/bundle.sh    # builds app/dist/Crateyard.app, with crateyardd inside
./app/scripts/dmg.sh       # optional: app/dist/Crateyard.dmg
```

## The engine alone

```sh
./build.sh                 # builds bin/crateyardd, ad-hoc signed with the virtualization entitlement
./bin/crateyardd image     # one time: downloads Alpine and builds the VM disks in ~/.crateyard
./bin/crateyardd run       # starts the VM and switches the docker context, Ctrl-C stops both
docker run --rm hello-world
```

## A different Alpine mirror

If Alpine's CDN is slow from your network, pick another mirror. The app's setup screen has the same option. The kernel and initramfs are checked against pinned SHA-256 hashes, so a mirror cannot swap them.

```sh
CRATEYARD_ALPINE_MIRROR=https://mirror.leaseweb.com/alpine ./bin/crateyardd image
```
