---
title: Management and API access
description: Manage gateway resources and call any API operation.
---

## Resources

```bash
bifrost status --output json
bifrost doctor
bifrost models list
bifrost providers list --query limit=20
bifrost credentials list openai
bifrost virtual-keys list --query search=developer
bifrost teams list
bifrost users list                       # Enterprise
bifrost resources list                   # discover every first-class resource
bifrost resources describe access-profiles
```

The first-class registry covers OSS resources (providers and credentials,
virtual keys, teams, customers, routing, model configs, pricing, prompts,
plugins, skills, webhooks, MCP, logs, notifications, and gateway config) plus
Enterprise resources (users, projects, business units, access profiles, RBAC,
audit logs, prompt deployments, administrative keys, alerting, guardrails,
circuit breakers, network trust, cluster, branding, licensing, and edge/device
policy). `bifrost resources list --output json` is the authoritative list for
the installed binary.

JSON-backed first-class management mutations and `bifrost api call` accept
either inline JSON or a file. They support credential-free dry runs, and
destructive operations require explicit confirmation. The generic
`bifrost request` command does not provide these safeguards:

```bash
bifrost providers create --file provider.json --dry-run
bifrost providers create --file provider.json
bifrost virtual-keys delete "$VK_ID" --dry-run
bifrost virtual-keys delete "$VK_ID" --yes
```

Two convenience commands have specialized input modes:

- `bifrost virtual-keys generate` uses named flags such as `--name`,
  `--provider`, and `--allowed-model`; it does not accept `--body` or `--file`.
- `bifrost credentials create` accepts `--body`/`--file` for complete JSON, or
  uses its named flags when neither body option is supplied.

## Operation-level access

The generated operation catalog combines the gateway's `openapi.json` with
`internal/operations/management.json`, which records audited OSS and Enterprise
management routes not yet present in public OpenAPI. Use `api list --search`
to discover their stable operation IDs:

```bash
bifrost api list --search virtual --tag "Virtual Keys"
bifrost api describe getVirtualKey
bifrost api call getVirtualKey --param vk_id="$VK_ID"
bifrost api call updateVirtualKey \
  --param vk_id="$VK_ID" \
  --file virtual-key-update.json \
  --dry-run
```

For a runtime route that is not in the bundled catalog, use the raw gateway
transport. Paths must remain relative to the configured gateway, preventing a
credential-bearing request from being redirected to another host. Paths with a
`.` or `..` segment, plain or percent-encoded, and path parameters containing one,
are rejected.

```bash
bifrost request GET /api/version --auth none
bifrost request GET /api/logs --query limit=10 --output json
bifrost request POST /v1/responses --auth inference --file request.json
bifrost request POST /v1/responses --auth inference --file request.json --stream
bifrost request GET /api/agent/usage-summary --auth agent --output json

# Structured spelling for scripts
bifrost http request GET /api/version --auth none
```

`--file` supplies a complete request body and is limited to 32 MiB. It does not
construct multipart uploads from a local file. For large or provider-specific
multipart File API uploads, use the provider SDK or an HTTP client until the
CLI exposes a dedicated streaming upload command; list, retrieve, download,
and delete operations remain available through the catalog.

`--timeout` covers the complete exchange for buffered requests. For `--stream`,
it limits response-header receipt only; the request context or user cancellation
controls the body lifetime after streaming begins.

## Inference

```bash
bifrost chat --model openai/gpt-5 --message "Hello"
bifrost chat completions openai/gpt-5 \
  -m "system:Be concise" -m "user:Hello" \
  --temperature 0.2 --max-tokens 200
bifrost infer embeddings --file embedding-request.json
```
