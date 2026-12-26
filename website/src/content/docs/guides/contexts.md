---
title: Contexts and credentials
description: Gateway contexts, keyring storage and environment variables.
---

```bash
bifrost context add local --base-url http://localhost:8080 --use
bifrost context list
bifrost context show
```

Non-loopback gateway URLs must use HTTPS. Plain HTTP is accepted only for
`localhost`, `127.0.0.1`, and `::1` development endpoints, preventing stored
credentials from being sent over a remote plaintext connection.

Contexts contain non-secret connection metadata. Credentials are stored in the
operating-system keyring and are deliberately separated by purpose:

```bash
printf '%s\n' "$BIFROST_TEST_VIRTUAL_KEY" | bifrost auth set-virtual-key --stdin
printf '%s\n' "$BIFROST_TEST_MANAGEMENT_KEY" | bifrost auth set-management-key --stdin
bifrost auth status
```

For an OSS gateway using dashboard password authentication:

```bash
printf '%s\n' "$BIFROST_TEST_ADMIN_PASSWORD" |
  bifrost auth login --username admin --password-stdin
bifrost auth logout
```

The following environment variables provide temporary or CI configuration.
Credential variables override keyring values when the command consumes that
credential:

- `BIFROST_BASE_URL`
- `BIFROST_CONTEXT`
- `BIFROST_VIRTUAL_KEY`
- `BIFROST_MANAGEMENT_KEY`
- `BIFROST_SESSION_TOKEN`
- `BIFROST_AGENT_TOKEN`
- `BIFROST_AGENT_VIRTUAL_KEY_ID`
- `BIFROST_OUTPUT`
- `BIFROST_CALLBACK_PORT` (fixed loopback port for the Enterprise SSO callback)

`BIFROST_AGENT_TOKEN` supplies an access token for the current process only.
Automatic SSO refresh requires the access/refresh pair stored by
`bifrost auth login` in a named context; environment-only and ad-hoc
`--base-url` authentication does not rotate an expired agent token.
