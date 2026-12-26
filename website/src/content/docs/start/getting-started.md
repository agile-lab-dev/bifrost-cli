---
title: Getting started
description: Install Bifrost CLI, connect a gateway and start a coding agent.
---

## Install

macOS and Linux:

```bash
curl -fsSL https://github.com/agile-lab-dev/bifrost-cli/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/agile-lab-dev/bifrost-cli/releases/latest/download/install.ps1 | iex
```

The scripts verify the SHA-256 checksum, install into `~/.bifrost/bin` and print
how to add it to `PATH`. They change no shell profile. Set `BIFROST_VERSION` to
install a given tag, for example `v1.0.0-rc.1`.

The binaries are not signed: macOS Gatekeeper and Windows SmartScreen can block
one downloaded with a browser. Use the scripts.

`bifrost update` installs the latest release over a build of a `vX.Y.Z` tag.
Source builds past a tag, with uncommitted changes or without a tag do not update.

## Connect a gateway

A context names a gateway. Add one, then store a virtual key in the operating-system keyring:

```bash
bifrost context add local --base-url http://localhost:8080 --use
printf '%s\n' "$BIFROST_VIRTUAL_KEY" | bifrost auth set-virtual-key --stdin
bifrost status
```

On Enterprise gateways, you can [sign in with your browser](/bifrost-cli/guides/enterprise-sso/) instead. See [Contexts and credentials](/bifrost-cli/guides/contexts/) for details.

## Start a coding agent

```bash
bifrost          # interactive launcher
bifrost claude   # or launch one agent directly
```

Next: the [launcher](/bifrost-cli/start/launcher/) and [coding agents](/bifrost-cli/guides/coding-agents/).
