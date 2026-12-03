# ARTEX Lite Hornet

A frozen-set variant of [ARTEX Lite](https://github.com/juhanimerilehto/agentic-cyber-framework-lite), 
removing per-dial scope friction for the owner's authorized cyber red-teaming workflows.

**Lite Hornet** implements **validate-once-then-frozen-set**: targets are declared and resolved at 
engagement start, their addresses pinned into an immutable frozen set, then the planner-worker loop 
runs ungated within that set. Undeclared targets remain unreachable.

> **Use it only on systems you own or are explicitly authorized to test.** See [NOTICE.md](NOTICE.md).

## What Changed from ARTEX Lite

| Aspect | ARTEX Lite | Lite Hornet |
| --- | --- | --- |
| **Scope resolution** | Per-dial: Check(target) on every connection | Once at start: Freeze(targets) resolves and pins |
| **Dial gate** | Every dial → Check → DNS lookup → gate decision | Every dial → frozen-set membership check (fast) |
| **DNS rebinding protection** | Per-dial pinning (addresses from that Check) | Upfront pinning (addresses never re-resolved) |
| **Ergonomics** | Each target needs approval or is re-checked | Hand the loop a target list, let it run |
| **Undeclared targets** | Denied by per-dial Check | Denied by frozen-set membership (not in set = unreachable) |

## The Frozen-Set Scope Model

```
Engagement start:
  operator declares targets (single host, list, or range)
       ↓
  Freeze(ctx, targets) → resolve DNS, validate, PIN addresses
       ↓
  immutable frozen set: {approved addresses}

During execution:
  planner-worker loop → tool (HTTP, browser, run_command)
       ↓
  dial(addr) → frozen.Contains(addr) ? allow : deny
       (fast membership check, no per-dial DNS, no per-dial gate)

Undeclared host:
  not in frozen set → dial fails (unreachable)
```

**Key invariants:**
1. Scope is declared and resolved **once** at engagement start
2. Resolved addresses are **pinned** into an **immutable** frozen set
3. Dials to addresses **in** the frozen set: **fast** membership check, **no** per-dial gate
4. Dials to addresses **not in** the frozen set: **denied** (not declared = unreachable)
5. The surrounding sandbox remains as the egress boundary, but the frozen-set membership 
   check is the in-binary guarantee

## Status

**Foundational build complete:** The frozen-set scope model is implemented (`internal/scope/`),
tested (8/8 tests pass), and builds successfully. The core invariants are enforced:

- ✅ Targets resolved once at `Freeze()`
- ✅ Addresses pinned into immutable `FrozenSet`
- ✅ Dials within frozen set: fast membership check, no per-dial gate
- ✅ Undeclared targets: denied (not in set = unreachable)
- ✅ Lab mode constraints enforced
- ✅ Address tricks (NAT64, 6to4, numeric forms) blocked

**Next steps:** Integrate the frozen-set model into the full ARTEX Lite engine (planner, worker,
tools, UI). The scope package is ready; the integration work remains.

## Architecture

```
internal/scope/
  scope.go     - Gate, Freeze(), FrozenSet, checkTarget (upfront validation)
  dial.go      - DialContext using frozen-set membership checks
  scope_test.go - 8 tests proving frozen-set model invariants
```

The frozen set is created once per engagement:

```go
gate, _ := scope.New(spec, resolver)
frozen, decisions, _ := gate.Freeze(ctx, declaredTargets)

// Later, during execution:
dialer := gate.DialContext(nil) // uses frozen set for fast checks
transport := &http.Transport{DialContext: dialer}
```

## Design Rationale

**Problem:** ARTEX Lite's per-dial `Check()` creates friction for the planner-worker loop.
Each connection resolves DNS and validates scope, even for a known, approved target.

**Lite Hornet solution:** Resolve and validate **once** at engagement start, freeze the approved 
addresses, then run the loop ungated within that set. The scope boundary stays real (undeclared 
= denied), but approved targets dial with no per-connection overhead.

**Not a weakening:** The frozen-set model does not remove scope enforcement. It moves the 
validation to engagement start (batch, upfront) instead of per-dial (scattered, repeated). 
Undeclared targets are still unreachable.

## Tests

```bash
go test ./internal/scope/...
```

All 8 tests pass:
- ✅ Config validation (bad rules rejected)
- ✅ Frozen-set model (targets resolved once, addresses pinned)
- ✅ Fast path (dials use membership check, not repeated DNS)
- ✅ Undeclared targets blocked (not in frozen set = denied)
- ✅ Lab mode (only loopback/private allowed)
- ✅ Address tricks blocked (NAT64, 6to4, numeric forms)
- ✅ CIDR range validation
- ✅ Idempotency (Freeze only once)

## Build

```powershell
.\build.ps1            # Windows -> dist\artex-lite-hornet.exe
```

```sh
make build             # Linux / macOS -> dist/artex-lite-hornet
```

Builds are static (`CGO_ENABLED=0`) and reproducible (`-trimpath`, no build ID).

## License

AGPL-3.0, like ARTEX and ARTEX Lite. See [LICENSE](LICENSE) and [NOTICE.md](NOTICE.md).

## References

- Base: [ARTEX Lite](https://github.com/juhanimerilehto/agentic-cyber-framework-lite) at commit `9fa505e`
- Original: [ARTEX](https://github.com/baarai/artex) by Autumn-27, maintained by BaaRai
- Runtime: [Norma](https://github.com/BaaRai/Norma) (Apache-2.0)
