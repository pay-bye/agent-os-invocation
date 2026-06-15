# Update Agent OS Invocation

Updates use tagged public module releases from `github.com/pay-bye/agent-os-invocation`.

Public update commands become adopter-truth only after U3 rewrites public module paths, U6
publishes public release artifacts, and U8 accepts clean-machine proof.

```sh
go get github.com/pay-bye/agent-os-invocation@v0.1.0-rc.1
go mod tidy
go test ./...
```

Before upgrading a driver framework dependency, verify the selected Agent OS invocation contract
version and the module release metadata. The catalog links to those sources; it does not decide
whether the update is compatible.
