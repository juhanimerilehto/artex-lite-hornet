# Notice

ARTEX Lite Hornet is a derivative work of **ARTEX Lite**, which is itself derived from **ARTEX**.

- Original ARTEX author: **Autumn-27** (`github.com/Autumn-27/artex`)
- ARTEX fork: **BaaRai** (`github.com/baarai/artex`), commit `613ae14`
- ARTEX Lite: **juhanimerilehto** (`github.com/juhanimerilehto/agentic-cyber-framework-lite`), commit `9fa505e`
- Agent runtime: **Norma** (`github.com/BaaRai/Norma`, Apache-2.0), used as a dependency

ARTEX is licensed under the GNU Affero General Public License v3.0, so ARTEX Lite Hornet is
also distributed under AGPL-3.0 (see `LICENSE`). Where design is ported from ARTEX (the intent
claim protocol), the original copyright is kept.

## Lite Hornet variant

This tree is the full Lite framework, not a scope-only extract. Hornet replaces
Lite's per-dial scope check with **validate-once-then-frozen-set**: targets are
declared and resolved when the engagement starts, pinned into an immutable
frozen set, and the planner, worker, HTTP client, browser proxy, and command
proxy then dial only inside that set. A host that was not declared stays
unreachable. Lab mode and the address-trick checks still apply.

## Intended use

ARTEX Lite Hornet is for security testing of systems you own or are explicitly
authorized to test: your own lab, your organization's assets with written
permission, or a bug bounty / vulnerability disclosure program within its
published rules. The tool refuses to run without a scope, and it denies
targets outside the frozen set. You remain responsible for staying within
your authorization and the law.
