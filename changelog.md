[fix]: the launcher shows `project refused`, not a rejected credential, when the gateway refuses the project of a flag or `.bifrost.yaml`; replacing it continues a first run, and picking `none` keeps the Project row
[fix]: `.bifrost.yaml` is also read when git is missing or refuses the repository; its parser errors hold no control characters, and `configure` quotes the project of the flag it suggests so that a shell does not expand it
[fix]: Claude Code started without a project from inside another Bifrost session no longer uses the outer session's project; project headers in `ANTHROPIC_CUSTOM_HEADERS` are dropped there, also your own
[fix]: the launcher asks again whether the gateway offers Enterprise SSO after a failed check, instead of hiding the sign-in until it closes, and no longer repeats an old worktree error after an agent install
[feat]: a committed `.bifrost.yaml` (`project-id` or `project-name`) sets the project of `bifrost <agent>`, `bifrost run <agent>` and the launcher; a project flag beats it, and `configure` ignores it with a note; the launcher has a Project row and a `p` key to replace or clear the project until it closes
[fix]: Bifrost no longer prints user:password from the gateway URL: `status`, `context list`, `context show`, `config get`, `auth login`, `configure vscode`, the launcher and the messages before an agent starts leave it out; scripts that read the URL from `config get base-url` or from `base_url` get it without the credentials, so add them yourself (breaking change)
[fix]: `bifrost <agent>` and `bifrost run <agent>` move a `virtual_key` in `config.json` into the keyring as the launcher does, instead of starting without a key; without a context they save the `default` one first, if `config.json` has a `base_url` and the keyring can be read
[feat]: Bifrost needs OpenCode 2.6.0 or later and installs `@opencode/cli`; `configure opencode`, `bifrost opencode` and the launcher refuse an older one, so remove 1.x with `npm uninstall -g opencode-ai` first. OpenCode no longer stores a credential: it runs `auth print-token --allow-virtual-key --format=json`, so `configure opencode` also works with SSO; it needs the `bifrost` binary at run time, refuses a `--base-url` other than the context's and removes a `providers.bifrost` entry; `bifrost opencode` removes `OPENAI_API_KEY` from OpenCode's environment (breaking change); rerun `bifrost configure opencode` to remove the key an earlier version saved
[feat]: `auth print-token --format json` prints the token and, when known, its expiry
[feat]: Codex CLI no longer stores a credential: `configure codex` and `bifrost codex` give it `auth print-token --allow-virtual-key` as the provider's `auth` command, so `configure codex` also works with SSO and a launch refreshes its token; `bifrost codex` removes `OPENAI_API_KEY` from Codex's environment, even one you exported; it needs Codex 0.118.0 or later and the `bifrost` binary at run time, and `configure codex` refuses a `--base-url` other than the context's (breaking change); rerun `bifrost configure codex` to remove the key an earlier version saved
[feat]: Antigravity CLI is no longer supported: `antigravity`, `agui`, `agy` and `anti-gravity` are unknown commands and agents (breaking change); run `bifrost unconfigure antigravity` before upgrading (if you already upgraded, reinstall the previous release to run it), or delete the block between `# >>> bifrost antigravity >>>` and `# <<< bifrost antigravity <<<` in `.bashrc` or `.zshrc`, which holds your virtual key, and restore `~/.gemini/antigravity-cli/settings.json`
[feat]: the launcher resolves the gateway, model, credential and project as `bifrost <agent>` does: it honours `BIFROST_*` variables, `--context`, `--project-id` and `--project-name`, and saves only what you edit; it refuses `--base-url` and ignores `BIFROST_BASE_URL` (breaking change)
[fix]: each context stores one model, set by the launcher or `config set default-model`; the model last picked in the launcher and `default_model` in `config.json` are no longer read (breaking change); pick the model again once
[fix]: an exported `BIFROST_VIRTUAL_KEY` now beats a stored Enterprise SSO session in `chat`, `infer`, `request`, model lists, launches and the credential command of a configured Claude Code, Copilot or Pi (breaking change); unset it to use the session
[fix]: `bifrost run <agent>` is the same as `bifrost <agent>`: global flags such as `--debug`, `--context` or `--output` after the agent name go to the agent, and the agent's own flags need no `--` (breaking change); put Bifrost's global flags before `run`
[fix]: `bifrost --worktree NAME <agent>` starts the agent instead of failing with `unknown coding agent "--worktree"`; `--config` and `--no-resume` with an agent name are refused
[fix]: the launcher offers to install an agent that is gone when you press Start, instead of creating the worktree and failing
[feat]: `bifrost <agent>` and `bifrost run <agent>` give Claude Code the Bifrost MCP server and remove a saved key, as the launcher does; the messages go to stderr
[feat]: the launcher passes Claude Code the Bifrost MCP server for each session, with a headers helper, so it takes the current gateway URL and credential, SSO included, and saves no key; `claude` started directly no longer has that server, and a launch removes the entry with a stored key that an earlier version saved (breaking change); run `bifrost configure claude` to have it outside the launcher
[feat]: `configure claude` adds a user-scope `bifrost` MCP server that stores no credential, and `unconfigure claude` removes it; a `bifrost` server of your own is kept
[feat]: `auth print-token --format headers` prints the credential as a JSON object of HTTP headers
[fix]: a multi-line string or array in Codex's `config.toml` is no longer read as tables or settings, so `configure codex` and `bifrost codex` keep it intact and set the Bifrost provider; they now refuse a `config.toml` that is not valid TOML, or that they cannot edit into valid TOML, and change nothing (breaking change)
[fix]: `mcp-clients reauthorize`, `mcp-clients reregister`, `access-profiles propagate`, `access-profiles deactivate`, `logs recalculate-cost` and the `api call` of every operation the gateway marks destructive, `redeliverWebhook` and `flushVaultCache` included, now require `--yes` (breaking change); add it to scripts that run them
[fix]: `auth whoami` with an SSO token now fails when the token comes from `BIFROST_AGENT_TOKEN`, or with `--base-url` or `BIFROST_BASE_URL` and no context (breaking change), instead of printing a stored identity that may belong to another user
[fix]: `auth logout` and `auth clear-*` with `--base-url` or `BIFROST_BASE_URL` and no context now fail (breaking change), instead of deleting the `default` context's credentials; ad hoc `auth logout` with `BIFROST_AGENT_TOKEN` also sent the stored `default` access token to that URL
[fix]: `skills bump-all-version` accepts the `--body` or `--file` that the gateway requires, and no longer sends a request without it
[fix]: `bifrost config set base-url` signs out of Enterprise SSO at the old gateway first, so the new one never receives its token; when the session cannot be cleared, the URL does not change; an invalid URL is refused
[fix]: a directory listed in `.worktreeinclude` that git does not ignore itself has its ignored files copied into the new worktree, instead of being skipped silently
[feat]: the model pickers of VS Code and GitHub Copilot CLI offer reasoning effort levels, as the gateway reports them per model or a default set; VS Code now sends `medium` by default (`high` for Claude models); rerun `bifrost configure vscode` or `configure copilot` to add them
[fix]: in a repository whose default branch is not `main`, `master`, `develop` or `dev`, a new worktree forks from that branch, not from `origin`
[fix]: `logs delete`, `mcp-logs delete`, `virtual-keys rotate-all`, `access-profiles propagate` and `prompt-sessions commit` ask for the `--body` or `--file` that the gateway requires, instead of sending a request without it
[feat]: the documentation site has its own logo and a new home page with a playable launcher and a resource explorer, drawn from data that `go test` keeps current, and it renders the worktree flowchart
[feat]: the launcher's Ready screen fits 80x24: a one-line logo, a Start button on top, the choices grouped under Agent, Gateway and More with their keys beside them, and a dot that says whether the gateway accepts you
[feat]: in the launcher, `q` or `Esc` on Quit & Discard quits, so pressing it twice leaves without saving
[feat]: the launcher opens at once, on **Start**, and runs its update, agent version and gateway checks together while you use it; `Enter` during the gateway check starts the agent as soon as the gateway accepts you
[feat]: the launcher offers an update in a notice (`y` installs it) instead of a dialog before it opens
[feat]: Claude Code no longer stores a credential with a virtual key either: `configure claude` and `bifrost claude` use `auth print-token --allow-virtual-key` as its `apiKeyHelper`; a configured Claude Code needs the `bifrost` binary at run time, and `configure claude` refuses a `--base-url` other than the context's (breaking change); rerun `bifrost configure claude` to remove the key an earlier version saved; `claude --bare` now needs `--settings ~/.claude/settings.json`
[feat]: when VS Code needs a key, `configure vscode` in a terminal copies your virtual key to the clipboard and brings VS Code to the front; `--no-clipboard` skips the copy and `--no-browser` now also leaves VS Code alone
[feat]: GitHub Copilot CLI no longer stores a credential, and `configure copilot` also works with SSO; a configured Copilot needs the `bifrost` binary at run time, and `configure copilot` refuses a `--base-url` other than the context's (breaking change); rerun `bifrost configure copilot` to remove the key an earlier version saved
[feat]: Pi no longer stores a credential, and a running session keeps working after the SSO token expires; `configure pi` also works with SSO; it needs Pi 0.81.0 or later and the `bifrost` binary at run time (breaking change); rerun `bifrost configure pi` to remove the key an earlier version saved
[feat]: `auth print-token --allow-virtual-key` prints the virtual key when there is no SSO session
[fix]: project trust decisions made in `bifrost pi` are kept
[fix]: `auth print-token` no longer calls the gateway every time, which delayed each model request of agents that use it as a token helper
[fix]: Pi models have thinking enabled; rerun `bifrost configure pi` to update a saved configuration
[fix]: the launcher shows failed worktree commands in red\n[fix]: new worktrees go under `.worktrees/` of the main checkout, also when Bifrost runs in a linked worktree\n[feat]: `Del` in the launcher's Worktree list deletes a worktree after you confirm, without `--force`, and keeps its branch
[feat]: the launcher's Worktree list filters as you type, and offers to create a worktree of the typed branch, asking for a base only when the branch is new; the worktree is created only when the agent starts; a folder under `.worktrees/` that holds another branch is an error; the long Worktree and Base lists scroll inside the launcher
[feat]: start any coding agent in a git worktree, new or existing, from the launcher's Worktree row (`w`) or `bifrost run <agent> --worktree NAME [--worktree-base BRANCH]`; `--worktree` after an agent alias still goes to the agent
[feat]: shell completion offers the agents' aliases, like `agui` for `antigravity`
[feat]: worktree support is removed (breaking change): the launcher's `w` key and the `--worktree` flag are gone; `bifrost claude --worktree NAME` still works because the flag now goes to Claude Code, so put Bifrost flags before it
[feat]: Gemini CLI is no longer supported (breaking change); if you ran `bifrost configure gemini`, run `bifrost unconfigure gemini` before you upgrade
[feat]: the launcher does not start an agent while the gateway rejects your credentials, and tells you to add a virtual key or sign in (breaking change for wrong or missing keys); `bifrost run` names both ways in its error
[fix]: a gateway that redirects in a loop now fails after 10 requests instead of being followed until a timeout or, for streaming, `Ctrl-C`
[fix]: the launcher's prompt to install a missing coding agent is a centered popup, not text in the bottom-left corner
[feat]: the launcher saves your changes on every way out, and you quit with Quit & Save (`x`) or Quit & Discard; Claude role models are now saved then too, instead of at once
[fix]: `Esc` in the launcher's agent and worktree popups cancels the change instead of keeping it
[fix]: starting an agent from the launcher no longer deletes or reverts a virtual key that was changed elsewhere or could not be read
[fix]: when the launcher cannot save a change, it shows the error and keeps the change instead of starting the agent
[fix]: the launcher says so when it cannot open the browser
[feat]: the `--tabs` terminal multiplexer is removed (breaking change): `--tabs` is now an unknown flag, and agents always run with native terminal passthrough
[fix]: the chooser shows its messages, such as session errors and SSO sign-in and install results, which were silently dropped without `--tabs`
[fix]: in the chooser, a long message no longer pushes the Ready screen or agent list to the left, editing the URL or virtual key keeps a session error, and "base URL is required" goes away as you type
[fix]: on macOS, bifrost no longer uses a full CPU core while an agent is open and idle
[fix]: `--help` and `-h` after `update`, `completion` and the `auth`, `config` and `context` actions print usage instead of running the command, so `auth logout --help` no longer logs you out
[fix]: Pi keeps its configured Bifrost models when the gateway's model list is unavailable, and the warning says that configured models are kept
[fix]: quitting the Home screen clears the terminal
[feat]: `bifrost configure claude` uses your Enterprise SSO session, when there is one, through a token helper instead of storing a virtual key, even if a virtual key is set
[fix]: a `bifrost claude` launch is no longer overridden by the gateway, key or helper that `configure claude` saved in `settings.json`
[feat]: the documentation has a compatibility table of one-off and `configure` with SSO and virtual keys, generated from the code like its other tables
[feat]: launch GitHub Copilot CLI through the gateway with `bifrost copilot`, and configure it with `bifrost configure copilot`
[fix]: the documentation site lists every environment variable, and its command, agent and resource tables are generated from the code
[feat]: documentation site at https://agile-lab-dev.github.io/bifrost-cli/, and the launcher's Docs, Report issue and Star links, logo and colours are Agile Lab's
[fix]: Pi and OpenCode list every gateway chat model, with its price and token limits, instead of only the selected one; `configure opencode` removes Bifrost models the gateway no longer lists
[fix]: typing `q` or `y` while editing the URL or virtual key on the Ready screen no longer quits or starts the update
[feat]: Pi and OpenCode cost stats use the gateway's model prices, and `bifrost models claude-pricing` prints them as Claude Code managed settings
[feat]: add the gateway's chat models to Copilot Chat in VS Code with `bifrost configure vscode`, and remove them with `bifrost unconfigure vscode`
[feat]: per-role Claude Code models on each context, via `bifrost context set-model`, `unset-model`, and `models`, or from the chooser with `c`
[fix]: cancelling the chooser's model picker keeps the previously selected model
[fix]: configuring Claude Code from another context no longer keeps the previous context's role models, and nested launches drop them
[fix]: launch OpenCode 2.x with --standalone instead of --model, so that OpenCode reads the generated Bifrost config [@CharlieKolb](https://github.com/CharlieKolb)
[feat]: Enterprise SSO sign-in over SSH and in dev containers: fixed callback port via --callback-port / BIFROST_CALLBACK_PORT, and pasting the redirected callback address into auth login [@R-droid101](https://github.com/R-droid101)
[feat]: CLI project ID/name selection for inference and coding harnesses, reversible native configuration, and Claude Desktop credential-helper JSON [@R-droid101](https://github.com/R-droid101)
[feat]: add optional browser login to auth print-token [@CallumWayve](https://github.com/CallumWayve)
[fix]: build with Go 1.27.5, which fixes four reachable standard library vulnerabilities (GO-2026-7038, GO-2026-7049, GO-2026-7051, GO-2026-7052)
[fix]: gateway errors redact the keys, tokens, cookies and passwords the CLI sent, and request and invalid-URL errors, `--debug` and `--dry-run` no longer print user:password from a URL
[fix]: gateway redirects that change the port are refused, including a loopback switch between http and https on default ports, and the refusal names only scheme, host and path
[fix]: request paths with a `.` or `..` segment, plain or percent-encoded, and path parameters containing one, are rejected before anything is sent
[fix]: underline colour in `--tabs` mode no longer resets the text style or turns on blink
[fix]: directories Bifrost creates for its config and state (`~/.bifrost` by default) are now 0700 instead of 0755; existing directories are not changed
[feat]: install on macOS, Linux and Windows from GitHub Releases with `install.sh` or `install.ps1`
[fix]: self-update reads GitHub Releases of agile-lab-dev/bifrost-cli instead of the upstream download host; reinstall builds made before this change
[fix]: `bifrost update` on a build that is not a release fails instead of reporting that it is up to date
[fix]: the update check is cached when bifrost is up to date, and accepting an update that no longer exists opens bifrost instead of prompting again
