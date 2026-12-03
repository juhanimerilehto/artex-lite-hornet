# Changelog

All notable changes to ARTEX Lite Hornet.

## v0.1.0-hornet — 2026-12-03

**Lite Hornet:** frozen-set scope model for authorized cyber red-teaming workflows.

### Changed from ARTEX Lite v0.1.0

- **Frozen-set scope model**: Targets are declared and resolved **once** at engagement start
  (`Freeze`), their addresses pinned into an immutable frozen set, then the planner-worker
  loop runs **ungated** within that set. Undeclared targets remain unreachable.
  
- **Upfront DNS resolution**: DNS is resolved once during `Freeze`, not per-dial. Addresses
  are pinned into the frozen set and never re-resolved, eliminating per-connection DNS lookups
  and rebinding checks.

- **Fast membership checks**: Dials to addresses in the frozen set use a fast membership check
  (`FrozenSet.Contains`) with no per-dial gate or DNS resolution.

- **Undeclared targets still blocked**: A host not in the frozen set is unreachable. The scope
  boundary is real; the validation moved from per-dial (scattered, repeated) to engagement
  start (batch, upfront).

### Implementation

- `internal/scope/scope.go`: `Gate.Freeze(targets)` resolves and validates targets once,
  returns `FrozenSet` and `Decision` list. `FrozenSet.Contains(addr)` is the fast check.
  
- `internal/scope/dial.go`: `DialContext` checks the frozen set, not live DNS or per-dial
  scope rules. Addresses not in the frozen set are denied with `DeniedError`.

- `internal/scope/scope_test.go`: 8 tests proving frozen-set invariants:
  - Targets resolved once at `Freeze`
  - Dials within frozen set: fast path, no per-dial gate
  - Undeclared targets blocked (not in set = unreachable)
  - Lab mode constraints enforced
  - Address tricks (NAT64, 6to4, numeric) blocked
  - Idempotency (Freeze only once)

### Status

Foundational build complete. The frozen-set scope model is implemented, tested (8/8 pass),
and builds successfully. Next: integrate into the full ARTEX Lite engine.

## Base: ARTEX Lite v0.1.0

Lite Hornet is built on ARTEX Lite at commit `9fa505e`. See the base repository's
[CHANGELOG.md](https://github.com/juhanimerilehto/agentic-cyber-framework-lite/blob/main/CHANGELOG.md)
for the full v0.1.0 feature list.
