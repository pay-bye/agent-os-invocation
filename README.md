# Agent OS Invocation

Agent OS Invocation is the public driver framework and library for executing work through the
published Agent OS invocation contract.

## Public Coordinates

Future public repository: `github.com/pay-bye/agent-os-invocation`

Future public module: `github.com/pay-bye/agent-os-invocation`

Public module commands become adopter-truth only after U3 rewrites public module paths, U6
publishes public release artifacts, and U8 accepts clean-machine proof.

## Documents

- [Install](docs/install.md)
- [Update](docs/update.md)
- [Governance](docs/governance.md)
- [Catalog Cross-Reference](docs/catalog.md)
- [Foundation](docs/foundation.md)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)

## Component-Owned Truth

Invocation compatibility is determined by:

- the published Agent OS invocation contract from `github.com/pay-bye/agent-os`
- release metadata published by `github.com/pay-bye/agent-os-invocation`
- this repository's conformance tests

The future catalog points to these sources. It does not decide compatibility.

## Verification

Run the unit gate from the repository root:

```sh
GOTOOLCHAIN=local bash scripts/verify.sh --unit
```
