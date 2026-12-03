# Developer quickstart and local environment contract

## TL;DR

- Argus supports Ubuntu 24.04 x86-64 with Bash for development and CI.
- Use the exact effective Go version declared by `go.mod`, Node.js 24.18.0,
  pnpm 11.19.0, GNU Make 4.3 or newer, a supported Git release, and Bash.
- Run `make doctor` to report the effective toolchain and `make bootstrap` for
  first-time dependency setup. Use `make verify` during development and run
  `make fmt` plus `make validate` before review.
- Ordinary validation needs no database, container runtime, cloud account, or
  credentials. Catalog persistence development additionally needs a local
  PostgreSQL 17 server; database integration tests create disposable databases
  only on an explicitly configured loopback server.
- Other operating systems, architectures, shells, and mixed-host setups
  are best-effort until they have a CI lane; required checks are never weakened
  to accommodate an unverified environment.

## Environment support contract

Support describes where maintainers expect the complete checked-in workflow to
work and where failures block a change. It does not imply support for every
editor, terminal, package manager, or host customization.

| Tier | Environment | Contract |
|:--|:--|:--|
| Verified CI | Ubuntu 24.04 x86-64 with Bash | Every pull request MUST pass Linux `make verify`, `make perfeng-episode-check` and `make race`, Linux `make supply-chain`, `make db-validate` against PostgreSQL 17.11 on Ubuntu, DBOS webhook integration, and the offline CI policy check. The reviewer confirms all applicable jobs passed before merge. |
| Supported local | Ubuntu 24.04 x86-64 with Bash | Contributors SHOULD be able to run the complete workflow. Reproducible platform defects are project defects. |
| Best-effort | Other maintained Linux distributions, macOS, ARM64, and other shells | The project accepts fixes that preserve the verified lanes, but does not promise platform-specific diagnosis or make these environments release gates. |
| Outside the contract | End-of-life operating systems or toolchains, 32-bit hosts, and environments that cannot execute the required checks | Contributors MAY use them for editing, but MUST verify through a supported environment or report checks as not run. |

The CI runner labels in
[the validation workflow](../../.github/workflows/validate.yml) are the
authority for verified operating systems. Adding a release-gating environment
requires a workflow change and corresponding update here. It does not require
an ADR unless it also changes a foundational technology or deployment boundary.
Run `make ci-policy-check` to compare job names, runner labels, and Make targets
in the validation workflow with the
[checked-in CI policy](../../tools/ci-policy-check/policy.json). The check is
offline and detects accidental workflow drift. Reviewers still inspect the
actual pull-request check results before merge.

## Required tools and version authority

| Tool | Requirement | Authority and purpose |
|:--|:--|:--|
| Git | A vendor-supported release that honors `.gitattributes` | Clone, branch, diff, and preserve the repository's LF line-ending contract. |
| Go | The exact effective version in [`go.mod`](../../go.mod) | Build and test the control plane and run pinned Go-based quality tools. |
| Node.js | 24.18.0 as declared by [`.node-version`](../../.node-version) | Author, generate, type-check, and test Effect Schema contracts. |
| pnpm | 11.19.0 as declared by [`package.json`](../../package.json) | Reproduce the Node dependency graph from [`pnpm-lock.yaml`](../../pnpm-lock.yaml). |
| Python and OpenSSH | Python 3.11 or newer and `ssh-keygen` with `-Y sign` and `-Y verify` | Run the synthetic Perfeng episode regression. |
| Release Verification CLI | Build the reviewed public revision below or set `RV` to an equivalent reviewed build | Run registration discovery, matched live attempts, archive and cost import in `make validate`. |
| GNU Make | 4.3 or newer | Provide the canonical command surface in the root [`Makefile`](../../Makefile). |
| Shell | Bash on Linux | Run setup and Git commands. Make recipes intentionally avoid shell-specific syntax. |
| Network | Required for initial tool resolution and fresh vulnerability data | Download dependencies pinned by Go and pnpm lock files, and query vulnerability databases. |
| PostgreSQL | Major version 17 for catalog persistence work | Run explicit migrations and the isolated `make db-validate` integration suite. |

Globally installed `golangci-lint`, `actionlint`, `govulncheck`, `go-licenses`,
`biome`, `tsx`, and `typescript` binaries are neither required nor
authoritative. Go quality-tool versions live in
[`tools/quality/go.mod`](../../tools/quality/go.mod), while actionlint and its
supply-chain tools live in
[`tools/actionlint/go.mod`](../../tools/actionlint/go.mod). Node tools remain
exact pnpm dependencies. The Makefile invokes all of them; IDE integrations are
optional feedback and do not replace `make validate`.

`make doctor` reports Git, Go, platform, toolchain mode, CGO, Node.js, pnpm, and
GNU Make information without printing repository paths, proxy URLs,
credentials, or the general process environment. The command does not replace
acceptance checks. When `GOTOOLCHAIN=auto` and the required Go version is
absent, the Go command can perform its standard toolchain download.

## First-time setup

Clone with one Git implementation and keep that implementation for the working
tree:

~~~sh
git clone https://github.com/stanimirivanov/argus.git
cd argus
git status --short
~~~

The initial status MUST be empty. Report the effective toolchain:

~~~sh
make doctor
~~~

Confirm that:

- `go version` and `GOVERSION` match the exact version in `go.mod`;
- `GOOS` and `GOARCH` describe the intended supported environment;
- Node.js reports 24.18.0 and pnpm reports 11.19.0;
- GNU Make is version 4.3 or newer; and
- Git is a maintained vendor release.

Build the reviewed Release Verification CLI once before the acceptance suite.
The pinned checkout uses its own Go version from its `go.mod`. Make uses
`.local/rv` by default.

~~~sh
git clone https://github.com/stanimirivanov/release-verification.git .local/release-verification
git -C .local/release-verification checkout --detach 3b71af73a4314fabcb0c441a0e73d399ef4db8dc
GOTOOLCHAIN=auto go -C .local/release-verification build -mod=readonly -o "$PWD/.local/rv" ./cmd/rv
~~~

Resolve every pinned dependency, then format and run the complete acceptance
suite:

~~~sh
make bootstrap
make fmt
git diff --check
make validate
~~~

The first run can be slower because Go and pnpm resolve pinned dependencies.
`make build` checks compilation without writing repository artifacts. Run
`make binaries` only when platform-native executables are needed under the
ignored `bin/` directory.
For a runnable local PostgreSQL service, explicit migrations, GitHub credential
setup, and DBOS evaluation, follow [Start Argus locally](local-start.md). With
an existing configured database and credentials, start the control plane with:

~~~sh
go run ./cmd/control-plane
~~~

It emits structured lifecycle logs and waits for `Ctrl+C`. The standalone
`--help` and `--version` options work without configuration or external
services; normal server startup requires the configured dependencies.

Argus keeps separate executables for the server (`control-plane`), privileged
schema administration (`migrate`), and CI/local workers. `catalog`, `select`,
`execution-evidence`, and `adaptation-evidence` still access PostgreSQL
directly as transitional administrative clients, not as a pattern for new CI
integrations. Executables return 0 for success or metadata, 1 for operational
failure, and 2 for invalid syntax. `go run` may wrap a child's nonzero exit
status; use a built binary when a script needs the exact code. See
[ADR-0022](../adr/0022-keep-purpose-specific-command-boundaries.md).

## Platform setup notes

### Ubuntu and other Linux distributions

Ubuntu provides Git and GNU Make through its package manager:

~~~sh
sudo apt-get update
sudo apt-get install --yes git make
~~~

Install the exact Go and Node.js versions declared by repository files from
their official distributions or an equivalently trusted managed source, then
activate pnpm 11.19.0 with Corepack or a trusted managed package. Other
maintained Linux distributions are best-effort until represented in CI.

## Daily development loop

Start from the issue and milestone required by
[CONTRIBUTING.md](../../CONTRIBUTING.md), preserve unrelated work, and keep one
pull-request-sized outcome. For an established environment, the normal loop is:

~~~sh
git status --short
make generate-contracts
make fmt
make verify
make validate
git diff --check
git status --short
~~~

`make verify` combines build, repository checks, and ordinary tests as the
Linux inner loop and remains network-independent after a successful
bootstrap. Focused `make check` and `make test` targets remain available while
editing. `make validate` is the required complete, non-mutating local
acceptance suite; it additionally runs `make race`, `make supply-chain`, and
the offline `make ci-policy-check` and `make perfeng-episode-check`.
Database or persistence changes MUST also run `make db-validate` with
`ARGUS_TEST_POSTGRES_URL` pointing to a disposable loopback PostgreSQL server.
Run `make doctor` again after changing Go, Git, Make, the host OS, architecture,
shell, or CI image.

## Network, credentials, and services

Ordinary builds, `make verify`, and `make validate` require no credentials,
local database, Kubernetes cluster, container runtime, object store, message
broker, or GitHub token. Catalog integration work uses the PostgreSQL setup
documented in [the database guide](postgresql.md). Do not add placeholder
infrastructure merely to anticipate later roadmap work.

`make bootstrap` needs access to Go module sources, checksum services, and the
package registry used by pnpm. After that, `make verify` is network-independent.
The `make supply-chain` portion of `make validate` needs the Go and npm advisory
databases unless they are current in local caches. Corporate proxies and
certificate authorities SHOULD be configured through approved host, Go,
Node.js, and pnpm settings. Do not disable checksum, certificate, lock, lint,
test, race, or vulnerability checks to bypass a network or trust failure.

When a required check cannot run, follow the
[constrained-environment protocol](../../CONTRIBUTING.md#verification-and-constrained-environments):
report the exact command as not run, explain the blocker and residual risk, and
identify the supported environment where it should run.

## Troubleshooting

### Go reports the wrong version

Run `go version` and `go env GOTOOLCHAIN`. Install or select the exact version
in `go.mod`. Automatic Go toolchain resolution is acceptable when the effective
version is exact; when network policy blocks it, install that version explicitly.

### `make` is missing or is not GNU Make

Run `make --version`. Install GNU Make 4.3 or newer and ensure its executable is
first on `PATH`.

### The checkout reports a formatting-only diff

Check the applicable Git attributes:

~~~sh
git check-attr text eol -- cmd/control-plane/main.go
~~~

The result MUST report `text: auto` and `eol: lf`. Preserve local changes before
repairing an older checkout. A fresh clone is the safest diagnostic comparison;
do not use a destructive restore merely to make formatting pass.

### Tool download or vulnerability lookup fails

Record the failing command and network error. Verify approved proxy,
certificate, DNS, and module-source configuration. Never report the check as
passed, switch to an unverified binary, or disable integrity verification.

### Race testing fails only on another architecture

Reproduce on a verified x86-64 environment. Other architectures remain
best-effort until a CI lane demonstrates the full suite. A platform expansion
must preserve race coverage rather than silently omit it.
