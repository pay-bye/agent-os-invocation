# Governance

Agent OS Invocation maintainers own the public driver framework, library releases, conformance
tests, and adopter documentation in `github.com/pay-bye/agent-os-invocation`.

## Decision Ownership

- The published Agent OS invocation contract is the compatibility input.
- Invocation library releases are owned by this repository's release metadata.
- Driver framework behavior is governed by tests in this repository.
- Selected public drivers own their own manifests, release metadata, and security policies.

## Catalog Boundary

The future `github.com/pay-bye/agent-os-catalog` repository is discovery only. It links to the
published invocation contract, invocation library release metadata, and driver-owned manifests.
Catalog entries do not decide compatibility.

## Release Authority

Public release authority begins when U3 rewrites public module paths, U6 publishes release
artifacts, and U8 accepts clean-machine proof.
