---
title: Contexts and credentials
description: Gateway contexts, keyring storage and environment variables.
---

A context names a gateway; [Getting started](/bifrost-cli/start/getting-started/#connect-a-gateway)
adds one and stores its virtual key.

```bash
bifrost context list
bifrost context show
```

Bifrost CLI sends its own requests over HTTPS, and over plain HTTP only to
loopback hosts such as `localhost`, `127.0.0.1` and `::1`. It does not check the
scheme of the URL it writes into an agent's configuration.

Contexts contain non-secret connection metadata. Credentials are stored in the
operating-system keyring and are deliberately separated by purpose:

```bash
printf '%s\n' "$BIFROST_TEST_MANAGEMENT_KEY" | bifrost auth set-management-key --stdin
bifrost auth status
```

For an OSS gateway using dashboard password authentication:

```bash
printf '%s\n' "$BIFROST_TEST_ADMIN_PASSWORD" |
  bifrost auth login --username admin --password-stdin
bifrost auth logout
```

Earlier versions kept the virtual key in `~/.bifrost/config.json` as
`virtual_key`. The launcher, `bifrost <agent>` and `bifrost run <agent>` move it
to the keyring for the current context, unless a key is already stored there.
Without any context, `bifrost <agent>` and `bifrost run <agent>`
first save the `default` one, if the file has a `base_url` and the keyring can be
read. A launch with `--context`, `BIFROST_CONTEXT` or only a gateway URL moves
nothing.

The following environment variables provide temporary or CI configuration:

<!-- generated:environment -->
| Variable | Value |
|---|---|
| `BIFROST_BASE_URL` | Gateway URL |
| `BIFROST_CONTEXT` | Named gateway context |
| `BIFROST_OUTPUT` | Default of `--output` |
| `BIFROST_MODEL` | Default model of `chat`, coding agents and `configure` |
| `BIFROST_VIRTUAL_KEY` | Inference virtual key |
| `BIFROST_MANAGEMENT_KEY` | Management API key |
| `BIFROST_SESSION_TOKEN` | OSS dashboard session token |
| `BIFROST_AGENT_TOKEN` | Enterprise SSO access token, for the current process only |
| `BIFROST_AGENT_REFRESH_TOKEN` | Enterprise SSO refresh token; only `auth status` reads it |
| `BIFROST_AGENT_VIRTUAL_KEY_ID` | ID of the assigned virtual key to use with SSO |
| `BIFROST_CALLBACK_PORT` | Fixed loopback port for the Enterprise SSO callback |
| `BIFROST_NO_UPDATE_CHECK` | `1` or `true` skips the launcher's update check |
<!-- /generated -->

The [launcher](/bifrost-cli/start/launcher/), `bifrost <agent>` and
`bifrost run <agent>` resolve the context, gateway, model, credential and project
the same way.

## Precedence

A choice made in the launcher comes first, then a flag, the environment and the
context. Flags and variables are never saved.

| Value | Order |
|---|---|
| Context | `--context`, `BIFROST_CONTEXT`, the current context |
| Gateway | `--base-url`, `BIFROST_BASE_URL`, the context, `base_url` in `config.json`. The launcher uses only the last two and `u`. |
| Model | the launcher's `m` or `--model`, `BIFROST_MODEL`, the context's default model |
| Credential | the launcher's `v` or `a`, the environment, the keyring |
| Project | the launcher's `p`, `--project-id` or `--project-name`, [`.bifrost.yaml`](/bifrost-cli/guides/projects/#project-file) for agent launches |

- Inference uses one credential. Within one source, the
  [Enterprise SSO](/bifrost-cli/guides/enterprise-sso/) session beats the virtual
  key where the agent or command accepts it. So an exported
  `BIFROST_VIRTUAL_KEY` beats a stored session, and `BIFROST_AGENT_TOKEN` beats
  both. `auth status` names the one in use. Explicit `x-bf-vk` or `Authorization`
  headers on `bifrost request` override this for that request.
- Management uses the management key, otherwise the OSS dashboard session.
- Persistent credentials require a named context. With `--base-url` or
  `BIFROST_BASE_URL`, and no `--context` or `BIFROST_CONTEXT`, only environment
  variables supply credentials, and `auth login`, `auth logout`, `auth set-*` and
  `auth clear-*` fail without changing stored credentials. `auth whoami` with only
  an SSO token fails too, because the identity is stored with a context. It also
  fails in a named context when `BIFROST_AGENT_TOKEN` supplies that token.
- Automatic SSO refresh uses the session that `auth login` stored in the named
  context, even if the rejected token came from the environment. Without a named
  context nothing is refreshed.
