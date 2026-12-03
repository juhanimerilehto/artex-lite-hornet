# Security Policy

ARTEX Lite Hornet drives network traffic on behalf of a language model, so its scope boundary
is a security control. This file says what that boundary is and how to report a way around it.

## Reporting a Vulnerability

Report privately to the maintainer: through GitHub's **Security → Report a vulnerability**
form where available, otherwise by direct message to the repository owner. Do not open a public
issue. Include the version (`artex-lite-hornet version`), the config (with keys removed), and
the smallest test or run log that shows the problem. You should get a first answer within a week.

## Supported Versions

Only the latest commit gets fixes while the project is in foundational status (pre-1.0).

## What Counts as a Vulnerability

Anything that breaks the frozen-set scope model's invariants:

- **Reaching an undeclared target**: A host not passed to `Freeze` being contacted by any tool
  (HTTP, browser, `run_command`), including through redirects, DNS rebinding, address encodings,
  or proxy bypasses.
  
- **Lab mode escape**: Lab mode reaching a public address.

- **Frozen-set bypass**: An address not in the frozen set being dialed after `Freeze`.

- **DNS rebinding after Freeze**: The frozen set being mutated or addresses re-resolved after
  `Freeze` returns.

- **Dial before Freeze**: A dial succeeding before `Freeze` is called.

Each confirmed issue gets a regression test in the test suite (`internal/scope/scope_test.go`).

## Out of Scope

- What the model chooses to test inside the authorized, frozen set. Scope and budgets are the
  controls; choose the declared targets to match your authorization.
  
- Findings about the targets you test; report those to their owners.

- External tools' own behaviour (nmap, nuclei, ...) beyond the frozen-set checks: a tool that
  ignores its arguments and discovers new targets on its own is limited only by what was declared
  at `Freeze`.

## Frozen-Set Model Guarantees

The frozen-set scope model guarantees:

1. **Declared once, frozen forever**: Targets are declared and resolved once at `Freeze`. The
   resulting `FrozenSet` is immutable.
   
2. **Membership = reachability**: An address in the frozen set is reachable. An address not in
   the frozen set is unreachable.
   
3. **No per-dial DNS**: After `Freeze`, dials resolve hostnames to pick an address, but the
   frozen-set membership check is what decides reachability. Current DNS answers cannot add
   addresses to the frozen set.
   
4. **Fast checks**: `FrozenSet.Contains(addr)` is a map lookup, not a DNS query or rule evaluation.

5. **Undeclared = denied**: A host not passed to `Freeze` cannot be reached. The scope boundary
   is real; the validation moved from per-dial to engagement start.

## Authorized Use Only

Lite Hornet is for security testing of systems you own or are explicitly authorized to test:
your own lab, your organization's assets with written permission, or a bug bounty / vulnerability
disclosure program within its published rules. The tool refuses to run without a declared scope
(`Freeze` with targets), and it denies addresses outside the frozen set. You remain responsible
for staying within your authorization and the law.
