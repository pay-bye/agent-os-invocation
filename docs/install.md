# Install Agent OS Invocation

Agent OS Invocation is consumed as a Go module from `github.com/pay-bye/agent-os-invocation`.

Public module commands become adopter-truth only after U3 rewrites public module paths, U6
publishes public release artifacts, and U8 accepts clean-machine proof. Until those gates pass,
this command documents the accepted public coordinate shape only.

```sh
go get github.com/pay-bye/agent-os-invocation@v0.1.0-rc.1
```

Applications import the invocation library and connect drivers to the published Agent OS invocation
contract. The catalog may link to the module release, but compatibility is determined by the
published contract and this module's release metadata.
