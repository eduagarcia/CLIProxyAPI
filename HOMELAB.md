# Homelab fork

This fork runs CLIProxyAPI on Eduardo's homelab (`docker-nas`, 192.168.1.16, CT 103 on Proxmox NAS).
Upstream is `router-for-me/CLIProxyAPI`; this repo follows its **release tags** automatically.

The full runbook (architecture, troubleshooting, accounts, NPM/OPNsense) lives in the homelab docs folder on Eduardo's PC: `/mnt/workspace/homelab/docs/cliproxyapi.md`.

## Branches

| Branch | What it is |
|--------|------------|
| `homelab` (default) | Upstream release tags merged in, plus our customizations and the automation. This is what runs. |
| `main` | Untouched mirror of the fork point. Not used. |

Our own changes go on `homelab` as normal commits. Keep them small and in separate commits, so merges stay easy to resolve.

## Automation (`.github/workflows/homelab.yml`)

Runs once a day at 06:00 America/Sao_Paulo (09:00 UTC), on demand (`gh workflow run`), and on every push to `homelab`:

1. `sync.sh` merges the latest upstream release tag (or the one you pass) into `homelab`. If `homelab` already has it, the run stops there.
2. `test-gate.sh` builds and runs `go test ./...`. Upstream's own suite has failing and flaky tests at release tags, so the gate only fails on **new** failures (tests that pass on the upstream tag but fail here, after two retries).
3. If the merge conflicts, or a clean merge fails the gate, **Claude Code** runs once (`claude -p`, prompt in `.github/homelab/claude-prompt.md`, auth from the `CLAUDE_CODE_OAUTH_TOKEN` secret). It resolves the conflicts, makes the gate pass and stages the result; the workflow commits it and runs the gate again. Its summary goes to the run summary and its transcript to the `claude-transcript` artifact. Claude never runs on your own pushes: if your push breaks the gate, the run just fails.
4. The image is built and pushed to `ghcr.io/eduagarcia/cliproxyapi:<tag>-hl.<sha>` (and `:latest`).
5. The workflow bumps the `image:` line in `deploy/homelab/docker-compose.yml` and pushes with `[skip ci]`. Portainer polls that file and redeploys.

Any failure opens an issue in this repo and deploys nothing; production keeps the previous image.

Secrets: `HOMELAB_PUSH_TOKEN` (fine-grained PAT for this repo with Contents, Workflows and Issues write; `GITHUB_TOKEN` can't push upstream's workflow changes) and `CLAUDE_CODE_OAUTH_TOKEN` (from `claude setup-token`).
Upstream's own workflows (release, Docker Hub, PR guards) are disabled in this fork's Actions settings.

## Our patches

- **Old management paths** (2027-01-01): upstream v8.2.0 retired `/v0/management/...` (PR #9463), but T3 Code's CLIProxy hub (Usage → Limits) and the Waybar CodexBar plugin still call three of them. `internal/api/server_management_v0_compat.go` serves `GET auth-files`, `GET auth-files/models` and `POST api-call` with the same handlers as `/v8/management`, when `HOMELAB_MANAGEMENT_V0_COMPAT=1` (set in the `Dockerfile`; off in tests, so upstream's tests stay unchanged). One line in `server_management.go` calls it. Remove it once T3 Code and the plugin use `/v8/management`.
- `server_management_v0_compat_test.go` is part of the gate: it fails the update, before any deploy, when a management path our clients use is gone.

- **Message ID copied, not sliced** (2027-01-02): since v8.1.44 the Claude continuity history kept each request's whole body (about 1 MB) alive through its `previous_message_id`; the proxy reached 9 GB and stalled docker-nas. One `strings.Clone` in `claude_executor_diagnostics.go`, the same line as upstream PR #9479 (issue #9478), so it merges clean once upstream has it. `claude_previous_id_retention_homelab_test.go` is part of the gate and fails if the bodies are retained again; keep it.

## Common operations

```bash
R=eduagarcia/CLIProxyAPI
gh workflow run homelab.yml -R $R                      # update now to the latest upstream release
gh workflow run homelab.yml -R $R -f tag=v8.0.48       # merge a specific upstream tag
gh workflow run homelab.yml -R $R -f rebuild=true      # rebuild/redeploy without a new release
gh run list -R $R -w homelab.yml -L 5                  # recent runs
gh run view -R $R --log-failed <run-id>                # why a run failed
```

Change the schedule by editing the `cron:` line in the workflow.

**Roll back:** edit `deploy/homelab/docker-compose.yml` to an older tag (list them with
`gh api /user/packages/container/cliproxyapi/versions --jq '.[].metadata.container.tags[]'`) and commit with `[skip ci]` in the message. Portainer picks it up within 5 minutes.
To stop following upstream for a while, disable the workflow: `gh workflow disable homelab.yml -R $R`.

## Runtime on the NAS

- Portainer stack `cliproxyapi` on `https://192.168.1.16:9443`, from this repo (`homelab` branch, `deploy/homelab/docker-compose.yml`), GitOps polling every 5 minutes.
- Memory: capped at 4 GB, `GOMEMLIMIT` 3 GiB (since 2027-01-02; normal peak under 1 GB). If it gets killed there, it is leaking: runbook, "Its memory keeps growing".
- Deploy watchdog: `/usr/local/bin/cliproxy-watchdog.sh` in the LXC, run every 15 min by `/etc/cron.d/cliproxy-watchdog`. If the running image still differs from `deploy/homelab/docker-compose.yml` 20 min after that file changed, it forces a Portainer git redeploy (with image pull). Log: `/var/log/cliproxy-watchdog.log` (only written on drift or errors).
- Data on `/mnt/nas_app/cliproxyapi/`: `config.yaml` (client API keys, management key), `auths/` (OAuth tokens of the logged-in accounts), `logs/`, `plugins/`. None of it is in git.
- API: `https://cliproxy.home.eduagarcia.com` (Nginx Proxy Manager, wildcard cert) or `http://192.168.1.16:8317`. Management panel: `/management.html`. Only reachable from the homelab LAN or Tailscale (devices on the ISP modem Wi-Fi need Tailscale on).
- Logging in an account: `docker exec -it cli-proxy-api ./CLIProxyAPI --claude-login --no-browser` (or `--codex-login`, etc.), or use the management panel. The OAuth redirect goes to `localhost:<port>` on the machine with the browser, so tunnel it first: `ssh -L 54545:localhost:54545 root@192.168.1.16` (Claude 54545, Codex 1455, Antigravity 51121).
