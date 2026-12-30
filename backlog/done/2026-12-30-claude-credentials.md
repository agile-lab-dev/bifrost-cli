# Claude Code: keep credentials out of agent files

Issue [#66](https://github.com/agile-lab-dev/bifrost-cli/issues/66). Part of #40.

## Goal

`configure claude` and `bifrost claude` write no credential into a settings file. Claude Code gets it at run time from
`bifrost auth print-token --allow-virtual-key` as `apiKeyHelper`.

## Decisions

Taken from the Pi and Copilot precedents (ADR-0012, ADR-0013), for review on the pull request:

- Virtual-key launches are covered too, not only `configure`.
- The run-time dependency on `bifrost` and the keyring is accepted. No plain-text opt-out.
- A rerun of `configure claude` migrates a saved key.

## Out of scope

The launcher's MCP attach passes the virtual key to `claude mcp add-json`. Other agents (#67, #69, #70).
