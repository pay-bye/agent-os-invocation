# Foundation

This source root owns the invocation-layer scaffold. It contains the local verification gate, boundary manifest, coverage baseline, architecture tests, and foundation summary for the sibling software.

Responsibilities:

- Consume the published invocation contract as an external input.
- Keep invocation-layer code out of the contract host.
- Keep contract-host internals out of invocation-layer imports.
- Accept exactly the founder-selected `drivers/codex-app-server/` root and reject unselected driver roots.
- Require every future production package to enter the boundary manifest and coverage baseline in the same implementation unit.

Non-goals:

- No unselected driver, reference driver, Agent OS live-state repair, production credential, deployment behavior, or customer data behavior is represented here.
- No local copy of the published invocation contract is canonical in this source root.
- This document summarizes the accepted foundation spec. It does not replace that spec.
