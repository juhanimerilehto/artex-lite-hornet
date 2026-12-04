# Changelog

All notable changes to ARTEX Lite Hornet.

## v0.1.0-hornet — 2026-12-03

The full ARTEX Lite framework, with the per-dial scope gate replaced by a
frozen set. Authorized lab and engagement use only.

### Scope

- `Freeze` runs once at `artex-lite-hornet run` (and inside `engine.Run` if
  the caller has not frozen yet). Declared hosts are resolved then and
  pinned. Include CIDRs become prefixes. Exclude prefixes always win.
- A refused declaration does not install the set.
- `DialContext` is the only outbound dialer for the HTTP transport, the
  browser proxy, and the command proxy. In-set dials do not re-check rules
  and do not re-resolve DNS. Undeclared hosts and addresses are refused.
- `run -target` (repeatable) pins extra hosts, addresses, or CIDRs that
  already match the include rules. `scope check` still answers the rules
  without freezing.
- The planner and worker are shown the frozen summary and told to stay
  inside it.
- Lab mode, numeric hosts, NAT64, 6to4, metadata, and link-local protections
  still apply. Wildcards are not expanded.

### Brought over from ARTEX Lite `9fa505e`

- Planner/worker engine on Norma, SQLite store, evidence-backed findings,
  approvals and hash-chained audit, rate limit, recorder, browser CDP proxy,
  `run_command` policy, local UI, doctor, report.
- CI (`go vet`, `go test -race`, `govulncheck`, `make cross`) and the
  release workflow.
- Module path and imports are `github.com/juhanimerilehto/artex-lite-hornet`.
  The binary is `artex-lite-hornet`. Config remains `artex-lite.toml`.

### Tests

- Scope: pin once, no DNS on later in-set dials, undeclared refused, lab
  mode, address tricks, dial before freeze.
- `internal/engine/security_test.go`: the Lite escape suite against a frozen
  set.
- `internal/engine/frozen_test.go`: an in-set dial through `engine.Run`
  hits the pinned address and does not resolve again; an out-of-set dial is
  a scope denial and does not hit the listener.

## Base

Hornet is built on ARTEX Lite at `9fa505ebf7fa0d1fac48fee86f555a2b76c9ec7d`.
The Lite changelog for the engine's earlier steps is in that repository.
