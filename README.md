# Bifrost CLI

Run your coding agents through a [Bifrost](https://github.com/maximhq/bifrost) gateway, and manage it, from one CLI.
A friendly fork by [Agile Lab](https://www.agilelab.it).

**[Documentation](https://agile-lab-dev.github.io/bifrost-cli/)**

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

## Quickstart

```bash
bifrost context add local --base-url http://localhost:8080 --use
printf '%s\n' "$BIFROST_VIRTUAL_KEY" | bifrost auth set-virtual-key --stdin
bifrost
```

## Learn more

- [Coding agents](https://agile-lab-dev.github.io/bifrost-cli/guides/coding-agents/)
- [Contexts and credentials](https://agile-lab-dev.github.io/bifrost-cli/guides/contexts/)
- [Enterprise SSO](https://agile-lab-dev.github.io/bifrost-cli/guides/enterprise-sso/)
- [Management and API access](https://agile-lab-dev.github.io/bifrost-cli/guides/management/)
- [CLI reference](https://agile-lab-dev.github.io/bifrost-cli/reference/cli/)
- [Build and test](https://agile-lab-dev.github.io/bifrost-cli/reference/development/)

See [CONTRIBUTING.md](CONTRIBUTING.md) to contribute. Licensed under [Apache 2.0](LICENSE).
