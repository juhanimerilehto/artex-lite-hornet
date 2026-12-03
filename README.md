# ARTEX Lite Hornet

ARTEX Lite Hornet is a complete, buildable variant of
[ARTEX Lite](https://github.com/juhanimerilehto/agentic-cyber-framework-lite)
(commit `9fa505e`). It is one static Go binary that plans and runs an
authorized security test: a planner queues intents, a worker carries each one
out with HTTP, a real browser, and allow-listed commands, and every result is
stored with the evidence that supports it.

Hornet keeps that engine and replaces Lite's per-dial scope gate with a
**frozen set**. Scope is declared and resolved once when the engagement
starts. After that, anything inside the set is dialed directly, and anything
that was never declared stays unreachable.

> **Use it only on systems you own or are explicitly authorized to test,
> and prefer a lab.** See [NOTICE.md](NOTICE.md) and [SECURITY.md](SECURITY.md).

## What is different from ARTEX Lite

| | ARTEX Lite | Lite Hornet |
| --- | --- | --- |
| When scope is decided | Every dial re-checks the rules and re-resolves DNS | Once, in `Freeze`, before the run starts |
| In-set dials | Rule check, then pin the addresses from that check | Membership of the frozen set; the pinned addresses are reused |
| Hostnames | Re-resolved on each dial, then pinned for that dial | A declared name is dialed at the addresses recorded at `Freeze`. It is never looked up again |
| Undeclared names | Denied by the per-dial check | Refused. A new name is not accepted just because it would resolve inside an included range |
| Lab mode, excludes, address tricks | Applied on every check | Applied while the set is built. A refused declaration does not install the set |

The sandbox around the process is still the network egress boundary. The
frozen set is the guarantee inside the binary: HTTP, the browser proxy, and
the command proxy all dial through `scope.Gate.DialContext`.

## Usage

Requires Go 1.26 (see `go.mod`). Chrome or Edge is optional and is used for
the browser tools.

```sh
artex-lite-hornet init -dir ./juice -name juice -mode lab
```

Edit `artex-lite.toml`. Put every host, address, or CIDR you intend to test
in `[scope] include`. In lab mode those rules may only name loopback, private,
or carrier-grade NAT ranges (or hostnames that resolve there). Set the goal
and the model, and export the API key named by `api_key_env`.

```sh
artex-lite-hornet scope check -config juice/artex-lite.toml app.lab 10.0.0.1
artex-lite-hornet run -config juice/artex-lite.toml -target app.lab
```

`scope check` answers the rules without freezing, so you can see why a target
would be refused. `run` calls `Freeze` once, prints every decision and the
pinned set, then starts the planner. Repeat `-target` to pin extra hosts,
addresses, or CIDRs that already match the include rules. A target the rules
refuse aborts the run and leaves nothing frozen.

Other commands: `findings`, `report`, `audit`, `ui` (read-only view of a past
run), `doctor`, `version`.

Wildcards such as `*.example.com` match names you declare. They are not
expanded into every subdomain. A name is pinned only when it is listed in
`include` or passed with `-target`.

## How a connection is allowed

1. `init` writes `artex-lite.toml`. Include and exclude rules are compiled when
   the gate is created.
2. `run` calls `Freeze` before any tool dials. Concrete include hosts and
   every `-target` are resolved once. Include CIDRs become prefixes. Exclude
   prefixes are kept and always win. The decisions are printed.
3. The planner is shown that frozen summary and queues work only against it.
4. `http_request` dials through the recorder's transport. The browser and
   `run_command` dial through the in-process proxy. Both use
   `Gate.DialContext`:
   - an address is dialed when it is in the pinned set or inside a compiled
     include prefix, and not excluded;
   - a declared hostname is dialed at its pinned addresses, with no DNS;
   - any other host or address returns `DeniedError` and is audited as a
     scope denial.
5. Command arguments are still checked before the process starts. After
   freeze, a known host or address is a membership test. An unknown name is
   looked up only to tell "does not resolve" from "not in the frozen set";
   that lookup never adds it to the set and never authorizes it.

Lab mode, numeric hosts (`2130706433`, `127.1`), NAT64, 6to4, IPv6 zones,
metadata (`169.254.169.254`), link-local, and multicast are refused while the
set is built, the same way Lite refused them on each dial.

## Build and test

```sh
make build        # dist/artex-lite-hornet
make cross        # windows/linux/darwin, amd64 and arm64
go vet ./...
go test ./...
```

```powershell
.\build.ps1       # dist\artex-lite-hornet.exe
```

Builds are static (`CGO_ENABLED=0`) and reproducible (`-trimpath`, no build
id). CI (`.github/workflows/ci.yml`) runs `go mod verify`, `gofmt`, `go vet`,
`go test -race`, `govulncheck`, and `make cross`.

## Layout

The tree is the Lite framework with the Hornet scope layer in place of the
per-dial gate:

- `cmd/artex-lite-hornet` — CLI (`init`, `scope check`, `run -target`, report, UI)
- `internal/scope` — `Freeze`, the immutable set, `DialContext`
- `internal/engine` — planner/worker loop, tools, prompts, security regression
- `internal/recorder`, `internal/browser` — HTTP capture and the scope proxy
- `internal/cmdpolicy`, `internal/guard` — command checks, approvals, audit
- `internal/store`, `internal/ui`, `internal/report` — SQLite, local UI, report

Design notes: [DESIGN.md](DESIGN.md) and [docs/DESIGN.md](docs/DESIGN.md).

## License

AGPL-3.0, the same license as ARTEX and ARTEX Lite. See [LICENSE](LICENSE)
and [NOTICE.md](NOTICE.md).

- Base: [ARTEX Lite](https://github.com/juhanimerilehto/agentic-cyber-framework-lite) at `9fa505e`
- Original: [ARTEX](https://github.com/baarai/artex) by Autumn-27, maintained by BaaRai (`613ae14`)
- Runtime: [Norma](https://github.com/BaaRai/Norma) (Apache-2.0)
