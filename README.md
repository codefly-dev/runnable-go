# Codefly Runnable for Go

The Codefly language agent for typed, finite Go operations: generate a handler and harness, compile portable native artifacts, and emit container build recipes.

**This checkout supports local Linux amd64 image builds through Builder.Build.**
The Go agent uses Core v1. The previously published v0.0.6 binary uses the
older protocol. Use a matching local build until a compatible release exists.
Native archive packaging remains unsupported.

`pkg/generate` turns a runnable's declared contract into the typed Go bindings and the author handler scaffold. The bounded profile maps to `string`, `int64`, `bool`, generated structs and `List`, and the contract's independent `optional` (the key may be absent) and `nullable` (the value may be null) declarations map to four distinct Go spellings, one per combination, so neither state can stand for the other. Generated files carry a `//go:build go1.24` constraint: absence is kept by the `encoding/json` `omitzero` option, which an older toolchain ignores in silence rather than rejecting.

`main.go` is the agent process, at the repository root because the manifest it embeds is: `go:embed` cannot reach outside its own directory, and a second copy of the agent's identity could drift from the published one. It serves the agent lifecycle over gRPC through `agents.Serve` — identity, capabilities and plugin commands, behind core's auth, health and handshake — and registers the Builder it advertises.

`pkg/agent` serves that Builder. `Load` resolves the `RunnableLocation` the CLI sends and re-derives both the release identity and the directory from the workspace declaration, so a request naming one release while pointing at another's directory is refused rather than generated into. `Create` scaffolds the author's handler and `go.mod` without overwriting either, then writes the generated bindings and harness beside them, bound to the release `Load` resolved. `RunnableBuildInputs` and `Package` report `UNSUPPORTED`, the contract's own word for a phase an agent does not implement: these phases require native archive evidence. The separate image path compiles a static binary and returns a measured Docker build plan.

`harness.go` and `codefly/main.go` are the generated invocation harness: it **serves** the operation over Connect/HTTP JSON on the procedure core pins, carrying the payload validation the bindings do not do and the call lifecycle a caller observes. A call is the bounded input document as the whole body, with the Work Context, the effect identity and the deadline as core's own headers; a success answers with the bounded output document the same way. The launcher framing it replaced — `codefly.runnable/v1`, two document paths in the environment and a result file — is gone with the native placement it existed for. Unlike the Python agent, which ships a harness package into the artifact, a Go harness is generated as standard-library-only source and compiled into the runnable — a contract carried beside a compiled binary could be edited after the build that measured it, while one compiled in is covered by the digest of the artifact that carries it. The harness shares the author's package so the caller's invocation identity reaches `Handle` through `InvocationFrom(ctx)`; the executable is a separate `main` because an imported package cannot also be one.

Bindings do not replace payload validation. The generated types carry the value types, the null states and the array states and nothing more, so the harness enforces required fields, undeclared keys, the signed 64-bit integer range and the refusal to coerce against the raw payload before decoding input or accepting output.

The [served harness](pkg/generate/harness.go) answers a successful call with
validated JSON. A declared `Fail` carries the owner's code. Timeouts, malformed
answers and lost responses leave the effect uncertain. The [served tests](pkg/generate/served_test.go)
exercise Core's classification of the HTTP response. No result file is involved.

### Revision checks on Invoke

**Before regenerating a served Runnable**, check whether its host sets a
nonempty `K_REVISION`. This includes [Cloud Run](https://docs.cloud.google.com/run/docs/container-contract)
and Knative Serving. The generated harness enforces the same rule for every
caller, including smoke tests and clients without a Runtime `cloud_run`
binding. There is no bypass flag.

Send exactly one quoted header such as `If-Match: "sample-00001-abc"` for
the approved short revision ID. A missing, stale, wildcard or duplicate
condition returns HTTP 412 before the handler runs. A match returns the
quoted revision in `ETag`. When `K_REVISION` is empty or unset, omit
`If-Match`. The harness rejects any supplied condition it cannot verify.

The revision check does not authorize a caller. The synthetic harness checks
Work Context presence only. Production use needs trusted admission and image
verification.

## What belongs here

Go handler templates, generated input/output types, the invocation harness, module/toolchain preparation, native compilation and packaging, and image recipes. Generated user handlers belong in their owner workspace.

| Component | Responsibility |
|---|---|
| [Codefly core](https://github.com/codefly-dev/core) | Generic Runnable resource, shared protocol/types and package/binding verification |
| This repository | Go generation, harness, toolchain/dependencies and build recipes |
| [Codefly CLI](https://github.com/codefly-dev/cli/issues/638) | Agent invocation over gRPC, commands, local process supervision and application image build/publish |
| [Orchestration](https://github.com/obin-ai/module-runtime/issues/63) | Installed releases, tasks, recorded invocations, progress and recovery |

The Go agent uses the same language-neutral handoff as Python. Adding it must not require another language-name branch in CLI or Orchestration. Agents emit image recipes; CLI executes and publishes application image builds.

## Shared baseline and delivery

This repository builds against `codefly-dev/core v0.20.9`. [Core PR #471](https://github.com/codefly-dev/core/pull/471) introduced `runnable.codefly.yaml`, agent kind `codefly:runnable` (`Agent_RUNNABLE`) and the immutable `RunnablePackage` and `RunnableBinding` contracts; [#473](https://github.com/codefly-dev/core/pull/473) and [#474](https://github.com/codefly-dev/core/pull/474) then closed [core #472](https://github.com/codefly-dev/core/issues/472), carrying a `RunnableLocation` through `Builder.Load`, adding `Builder.RunnableBuildInputs`, returning the archive's start command from `Builder.Package`, and freezing the invocation contract, which is now `codefly.runnable.served/v1`. The agent name is `go`; distribution uses the `runnable-go` prefix.

The agent/CLI interface and the invocation framing are now merged in core, and [runnable-python](https://github.com/codefly-dev/runnable-python) has qualified them with a working harness and native packaging. This repository implements that same proven contract — reusing its seam rather than defining a Go-specific one — and both harnesses serve the identical routes and headers, which a test reads from core rather than restating.

Qualification includes real typed I/O, cross-language schema compatibility, failure/interruption, immutable version selection, reconnect behavior and scoped cleanup. Direct binary execution or a manually submitted Kubernetes Job alone does not establish the durable execution path.

[Core #470](https://github.com/codefly-dev/core/issues/470) remains the parent delivery specification. Repository creation does not bring domain-module adoption, engine changes, infra-base or canonical handbook work into this milestone.

See [LICENSE](LICENSE) for the repository's licensing terms, matching the existing Codefly service agents.

## Local image and I/O check

Start with the matching `codefly-dev/cli` checkout's
[local CLI build](https://github.com/codefly-dev/cli/blob/main/docs/runnable.md#build-a-local-image).
Check that `codefly build runnable --help` lists `--image-repository`.
For unreleased changes use the workspace copy of each linked guide.
Use a disposable `CODEFLY_HOME` throughout. From this repository run
`codefly agent build --dir . --native-only`, then export
`CODEFLY_AGENT_SOURCE=local`. The native flag selects the host for the
agent executable. The application targets Linux amd64.

Confirm `codefly agent info runnable --agent=go:0.0.6` reports Builder
and startup protocol 1 for this checkout. If the handshake fails, check
[the agent version and source packager](agent.codefly.yaml), the CLI on PATH,
and the selected cache. Rebuild the pinned agent with the matching Core
version. Keep the handshake check enabled.

From an empty scratch directory with that CLI and environment run

```sh
codefly init workspace probe --layout modules --default
cd probe
codefly add module owner --yes
codefly add runnable increment --module=owner --agent=go:0.0.6 --handler=handler.go
```

Use the local manifest version for the agent. In the authored declaration
under `modules/owner/runnables/increment`, set both input and output to
`fields: [{name: value, type: integer}]`. Use this synthetic handler in
`handler.go`.

```go
package increment

import "context"

func Handle(ctx context.Context, in Input) (Output, error) {
    return Output{Value: in.Value + 1}, nil
}
```

From the workspace run
`codefly build runnable owner/increment --image-repository=local --json`.
Use a disposable prefix since rebuilding replaces the local tag. The runtime
repository owns the cross-project check. With `RUNNABLE_INCREMENT_IMAGE` set
to the returned `local_image_id`, run the optional `TestLocalIncrementImage`
in `obin-ai/module-runtime` using the
[Runtime image check](https://github.com/obin-ai/module-runtime/blob/main/modules/runtime/services/tasks/code/pkg/runnable/README.md#optional-local-image-check). This sends
7 and expects 8 over Core's served procedure using synthetic credentials.

The agent regenerates in private staging. Declare each required source file in
entrypoint inputs alongside go.mod. The handler is included automatically.
A local toolchain, read-only module resolution, disabled module downloads
and CGO disabled keep this path suitable for self-contained handlers. The
scratch image contains the executable alone, without a shell or CA bundle.
An explicit Core listen address takes precedence over the platform's PORT.
The CLI owns image construction. Publication and installation are separate.
