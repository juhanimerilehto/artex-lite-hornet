# ARTEX Lite Hornet: Design and Invariants

This document records the design decisions the frozen-set scope model depends on.

## Frozen-Set Scope Model

Lite Hornet removes per-dial scope friction: targets are declared and resolved **once** at
engagement start, their addresses pinned into an immutable frozen set, then the planner-worker
loop runs ungated within that set. Undeclared targets remain unreachable.

### Invariants

1. **Declared once, frozen forever**: Targets are passed to `Freeze(ctx, targets)` once per
   engagement. `Freeze` resolves DNS then and pins the resolved addresses. The resulting
   `FrozenSet` is immutable. `Freeze` can be called only once per `Gate`.

2. **Membership = reachability**: An address `a` is reachable if and only if
   `frozenSet.Contains(a)` returns `true`. An address not in the frozen set cannot be dialed.

3. **No per-dial DNS for scope**: After `Freeze`, dials resolve hostnames to pick an address
   from the frozen set, but the frozen-set membership check decides reachability. Current DNS
   answers cannot add addresses to the frozen set.

4. **Dial before Freeze fails**: `DialContext` returns an error if called before `Freeze`.
   The frozen set must exist before any connection.

5. **Undeclared = denied**: A host `h` not passed to `Freeze` cannot be reached. If `h` resolves
   to address `a`, and `a` is not in the frozen set (because `h` was not declared), the dial
   fails. The scope boundary is real; the validation moved from per-dial to engagement start.

6. **Lab mode constraints at Freeze**: Lab mode denies any declared target that resolves to a
   public address. The frozen set in lab mode contains only loopback and private addresses.

7. **Address tricks blocked at Freeze**: Numeric host forms (`2130706433`, `127.1`, `0x7f.0.0.1`),
   NAT64 (`64:ff9b::a00:5`), 6to4 (`2002:7f00:1::1`), and similar encodings are denied during
   `Freeze`. The frozen set contains only plainly-written addresses.

8. **Sensitive addresses need explicit inclusion**: Cloud metadata (`169.254.169.254`),
   link-local, multicast, and unspecified addresses are denied unless a CIDR include rule
   covers them. The frozen set does not silently include them.

9. **Exclude always wins**: If a target matches an exclude rule or resolves to an excluded
   address, it is denied at `Freeze` and never enters the frozen set.

10. **Fast checks**: `FrozenSet.Contains(addr)` is a map lookup (O(1)), not a DNS query or
    rule evaluation. Dials within the frozen set are ungated.

### Code Structure

| File | Responsibility |
| --- | --- |
| `scope.go` | `Gate`, `Freeze(targets)`, `FrozenSet`, upfront validation (`checkTarget`) |
| `dial.go` | `DialContext` using `FrozenSet.Contains` for fast membership checks |
| `scope_test.go` | Tests proving every invariant above |

### Frozen-Set Lifecycle

```
1. Engagement start:
   operator declares targets (["app.example.com", "192.168.1.0/24"])

2. Freeze:
   gate.Freeze(ctx, targets)
     → resolve DNS for each target
     → validate (include/exclude, lab mode, address tricks)
     → pin approved addresses into FrozenSet
     → return (FrozenSet, []Decision, error)

3. Execution:
   planner-worker loop → tool → dial(addr)
     → frozenSet.Contains(addr) ?
        yes → dial proceeds (fast path)
        no  → DeniedError("not in frozen set")

4. Undeclared host:
   dial("evil.com") → resolve → addr
     → frozenSet.Contains(addr) == false
     → DeniedError
```

### Comparison with ARTEX Lite

| Aspect | ARTEX Lite | Lite Hornet |
| --- | --- | --- |
| **When scope is checked** | Per-dial: `Check(target)` on every connection | Once: `Freeze(targets)` at engagement start |
| **DNS resolution** | Per-dial: `Check` resolves DNS every time | Once: `Freeze` resolves, pins addresses |
| **Dial gate** | Every dial → `Check` → DNS → rule evaluation → allow/deny | Every dial → `frozenSet.Contains(addr)` (fast) |
| **Rebinding protection** | Per-dial pinning (addresses from that `Check` call) | Upfront pinning (addresses never re-resolved) |
| **Ergonomics** | Each target needs re-approval or is re-checked | Hand the loop a target list, let it run |
| **Undeclared targets** | Denied by per-dial `Check` | Denied by frozen-set membership (not in set = unreachable) |

### Why Frozen-Set?

**Problem:** ARTEX Lite's per-dial `Check()` creates friction. The planner-worker loop must
validate every connection, even for a known, approved target. Each connection resolves DNS and
evaluates the include/exclude rules.

**Solution:** Resolve and validate **once** at engagement start. Pin the approved addresses into
an immutable frozen set. During execution, dials use a fast membership check with no per-dial
gate or DNS lookup. The scope boundary stays real (undeclared = denied), but approved targets
dial with no per-connection overhead.

**Not a weakening:** The frozen-set model does not remove scope enforcement. It batches the
validation upfront (engagement start) instead of per-dial (scattered, repeated). Undeclared
targets are still unreachable: not in the frozen set = denied.

### Security Boundaries

The frozen-set membership check (`FrozenSet.Contains`) is the in-binary guarantee that only
declared targets are contacted. The surrounding sandbox remains as the egress boundary, but
it is not the only control.

**Residual risk:** An external tool that ignores its arguments and discovers new targets itself
is limited only by what was declared at `Freeze`. The frozen-set check applies to the dial, not
to what the tool searches for internally.

### Integration Notes

To integrate the frozen-set model into the full ARTEX Lite engine:

1. At engagement start, collect the declared targets (from config, command-line, or planner).
2. Call `gate.Freeze(ctx, targets)` once. Store the `FrozenSet`.
3. Pass `gate.DialContext(nil)` to the HTTP transport, browser proxy, and command proxies.
4. Dials will use `FrozenSet.Contains` for fast checks. No per-dial `Check` needed.
5. The planner-worker loop runs ungated within the frozen set.

### Test Coverage

All invariants are covered by tests in `scope_test.go`:

- ✅ Config validation (bad rules rejected)
- ✅ Frozen-set model (targets resolved once, addresses pinned)
- ✅ Fast path (dials use membership check, not repeated DNS)
- ✅ Undeclared targets blocked (not in frozen set = denied)
- ✅ Lab mode (only loopback/private allowed)
- ✅ Address tricks blocked (NAT64, 6to4, numeric forms)
- ✅ CIDR range validation
- ✅ Freeze idempotency (only once per gate)
- ✅ Dial before Freeze fails

Each test proves a design decision. A change that breaks an invariant must update both the code
and the tests, making the trade-off explicit.
