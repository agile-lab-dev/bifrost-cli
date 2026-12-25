# AGENTS.md

Bifrost CLI project guidelines for agents.

## Project Overview
**Read the [README.md](README.md)** for what the CLI does.

## Contributing
**Read [CONTRIBUTING.md](CONTRIBUTING.md)** before doing any changes.

## Architecture
**Read [ARCHITECTURE.md](docs/ARCHITECTURE.md)** before changing structure, boundaries or contracts.

See [@AGENT_BEHAVIOR.md](agent-instructions/AGENT_BEHAVIOR.md) for agent default behavior.

## Temporary: golden files (one time only)
The first time a golden test fails, do not run `-update` yet. First propose which golden cases and lines to
remove or narrow, and get the user's approval. Apply the reduction, then delete this section in the same change.
