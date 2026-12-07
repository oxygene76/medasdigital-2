# medasdigital-2

Cosmos SDK chain, originally scaffolded with Ignite (depinject, `app/app_config.go`).

| | |
|---|---|
| Mainnet chain ID | `medasdigital-2` |
| Binary | `medasdigitald` |
| Bech32 prefix | `medas` (`medasvaloper`, `medasvalcons`) |
| Denom | `umedas` |
| Stack (branch `feat/upgrade-v3`, upgrade `v3`) | Cosmos SDK v0.53.9, CometBFT v0.38.27, wasmd v0.61.17 (wasmvm v3.0.10), ibc-go v10.7.0 |
| Stack of mainnet v2.0.0 | Cosmos SDK v0.50.15, CometBFT v0.38.26, wasmd v0.54.10 (wasmvm v2.2.9), ibc-go v8.8.0 |
| Go | 1.26.11 (go.mod: `go 1.25.8`, `toolchain go1.26.11`). v2.0.0 was built with 1.26.8, v1.0.1 with 1.22.11 |

Layout:
- `app/` – app wiring. Most modules go through depinject (`app_config.go`); IBC and wasm are wired manually (`ibc.go`, `wasm.go`); ante handler in `ante.go`.
- `x/medasdigital` – custom module, still the unchanged Ignite scaffold (empty params, only `MsgUpdateParams`, ConsensusVersion 1). This is where the planned commit/reveal notary goes.
- `x/tokenfactory` – token factory module (ConsensusVersion 1).
- `proto/` – protobuf sources and buf templates. Generated code goes to `x/*/types` (gogo) and `api/` (pulsar).
- `genesis/mainnet/` – mainnet genesis. `binaries/` – historically committed release binaries (do not add new ones, see below).

## Build

Needs Go 1.26.x **and a C compiler** (gcc): wasmvm requires CGO. Without gcc, CGO
is silently off and wasmd fails to compile (`NewKeeper` type errors in
`x/wasm/keeper/test_common.go`).

```sh
make build          # -> bin/medasdigitald, tags "netgo ledger", same flags as the release
go build ./...
```

`make build` links `libwasmvm.x86_64.so` dynamically (development only); it finds
the library through its RUNPATH in the Go module cache.

Release binaries are built statically (libwasmvm_muslc) and reproducibly in Docker:

```sh
make build-release [VERSION=<tag>]   # -> build/release/medasdigitald + .sha256
```

Refuses to run on a dirty tree. Image by digest (`golang:1.26.11-alpine3.24`), Alpine
packages by version, libwasmvm_muslc (v3.0.10) by sha256 and modules by go.sum are
pinned (see `Dockerfile`). The result must show `ldd: not a dynamic executable`.
- The build is reproducible: a build with and one without the Docker cache give the
  same sha256 at the same commit.
- If a pinned Alpine package disappears from the repository, the build stops on
  purpose; update the pin to the version in the pinned image (`apk policy <pkg>`).
- Operators use the release binary and compare its sha256; whoever builds
  themselves uses this Docker build only.

`make build` fails on purpose if Go is not 1.26.x (consensus safety). Do not change
the Go version without coordinating with the validators.

Vulnerability scan: `govulncheck ./...`, or on the release binary
`govulncheck -mode=binary build/release/medasdigitald`, built with the same Go version:
`GOBIN=$PWD/build/tools-go126 go install golang.org/x/vuln/cmd/govulncheck@latest`.

## Test

```sh
go test ./...
```

Only the Ignite default tests exist (`app`, `x/*/keeper`, `x/*/module`, `x/*/types`).

## Protobuf

```sh
make proto-gen      # regenerate *.pb.go, *.pb.gw.go, *.pulsar.go
make proto-check    # regenerate and fail if the committed files differ
```

Runs buf directly with buf and the plugins at the versions pinned in `go.mod`
(`tools/tools.go`), installed into `build/tools`. No Ignite and no Docker needed; the
first run needs network access to buf.build for the deps in `proto/buf.lock`.
This reproduces the committed generated files byte for byte.

Never edit generated files by hand. Change the `.proto` and run `make proto-gen`.

## Local testnet

```sh
make build
scripts/localnet.sh          # = up: wipe ./.localnet, fresh chain, start node, smoke test
scripts/localnet.sh init     # wipe + fresh chain, without starting it
scripts/localnet.sh start    # (re)start the existing chain; BINARY=... selects the binary
scripts/localnet.sh status   # height and balances
scripts/localnet.sh smoke    # bank-send smoke test against the running node
scripts/localnet.sh stop
```

- Chain ID `medasdigital-local`, denom `umedas`, home `./.localnet/home`, log `./.localnet/node.log`.
- Test keyring (`--keyring-backend test --home .localnet/home`) with `validator`, `alice`, `bob`.
- Gov voting period and max deposit period 60s (expedited 30s), block time about 1s.
- Listens on 127.0.0.1 only. Ports: RPC 36657, P2P 36656, gRPC 39090, REST 11317 (override with `RPC_PORT`, `P2P_PORT`, `GRPC_PORT`, `API_PORT`).

Example CLI call against the localnet:

```sh
bin/medasdigitald --home .localnet/home q bank balances $(bin/medasdigitald --home .localnet/home keys show alice -a --keyring-backend test) --node tcp://127.0.0.1:36657
```

## Upgrades

Mainnet was upgraded from v1.0.1 to v2.0.0 through `x/upgrade` (upgrade `v2`,
5 October 2026, height 10273674). Upgrade `v3` (Cosmos SDK v0.53, ibc-go v10,
wasmd v0.61 with wasmvm 3) is prepared on branch `feat/upgrade-v3`.

Layout:
- `app/upgrades/types.go`: `upgrades.Upgrade{UpgradeName, CreateUpgradeHandler, StoreUpgrades}`.
- `app/upgrades/<name>/`: one package per upgrade:
  - `v2` only runs `RunMigrations`;
  - `v3` runs `RunMigrations` (ibc 6 -> 8, transfer 5 -> 6) and deletes the stores
    `capability` and `feeibc` (modules removed with ibc-go v10). Their old entries stay
    in the x/upgrade version map (`SetModuleVersionMap` only writes).
- `app/upgrades.go`: the `Upgrades` list, `setUpgradeHandlers()` and
  `setUpgradeStoreLoader()`. The store loader reads `data/upgrade-info.json`, is
  skipped for `--unsafe-skip-upgrades` heights, and is only set for known plan names.
- `app/app.go` calls both **after** `registerIBCModules` and **before** `app.Load()`:
  - The handlers migrate over the whole module manager, which must include the
    manually wired IBC and wasm modules.
  - `app.Load()` seals the BaseApp, and `SetStoreLoader` panics after that.

Adding an upgrade:
1. Create `app/upgrades/vN/upgrades.go` with `UpgradeName = "vN"`, a handler that
   runs `mm.RunMigrations` plus any custom logic, and `StoreUpgrades`. New modules
   go into `Added`, which is required, otherwise their store is missing; removed
   modules go into `Deleted`.
2. Append it to `Upgrades` in `app/upgrades.go`. Never remove an upgrade that has
   been applied on mainnet: the binary would then refuse to process blocks.
3. For changed module state, bump that module's `ConsensusVersion` and register a
   migration in its `RegisterServices`.
4. Run `scripts/upgrade-test.sh` (with `UPGRADE_NAME=vN`, `OLD_BINARY` = the
   currently deployed release and `EXPECTED_MIGRATIONS`).

Upgrade test (`scripts/upgrade-test.sh`, about 5 minutes, no Cosmovisor):
- Binaries:
  - old = the deployed release, default `build/upgrade-old/medasdigitald` (copy the
    v2.0.0 release binary there); its sha256 is checked against `OLD_SHA256`
    (default: the v2.0.0 release). Both binaries are static and map no libwasmvm.
  - new = the static `make build-release` output (skip the build with `SKIP_BUILD=1`).
- Before the upgrade the module versions must equal `scripts/mainnet-module-versions.json`.
- After the upgrade they must equal the list before with exactly the changes in
  `EXPECTED_MIGRATIONS` (default `ibc=8 transfer=6`).
- `app/ante.go` keeps `wasmkeeper.NewTxContractsDecorator()` (decided). It is
  the wasmd setup-cost discount for repeated calls to the same code in a tx,
  and without it the keeper logs a warning on every contract call.
- Flow:
  1. On the old binary, create state: bank, wasm (store, instantiate, query), x/group
     (group, policy, proposal, vote) and a tokenfactory denom.
  2. Gov upgrade proposal, then the halt.
  3. Swap the binary.
  4. Verify:
     - state at the last pre-upgrade height is identical via both binaries,
     - module versions: exactly the expected migrations,
     - libwasmvm-version 2.2.9 -> 3.0.10,
     - wasm execute, new upload, group exec, distribution withdrawal,
       tokenfactory update, a gov proposal and bank send all work,
     - transactions signed by the old binary are accepted (both sign modes).
  5. Genesis export plus `genesis validate`.
- The test of `v2` (from v1.0.1, with a system libwasmvm) is in the git history.
- `make build-upgrade-binaries` (old from `OLD_REF`, new dynamic) still exists for
  development builds.
- The Wasm directory (contract code and cache) is `<home>/wasm`, not
  `<home>/data/wasm`; `app.DefaultNodeHome` takes `--home` from the command line.
  Copies and backups need both. A new wasmvm version builds a new cache directory
  and leaves the old one untouched.

Behaviour worth knowing (verified on the localnet for `v2` and `v3`):
- **At the upgrade height the old binary does not exit.** It logs
  `UPGRADE "vN" NEEDED` and `CONSENSUS FAILURE!!!`, and the process keeps running.
  `/status` then shows the upgrade height (the block is stored), while
  `/abci_info` shows the last committed app height (one lower). Stop it and start
  the new binary.
- **Old binary after the upgrade:** it starts, then fails at the first block with
  `wrong app version 0, upgrade handler is missing for vN upgrade plan`. Nothing
  is committed, and the new binary continues cleanly.
- **New binary before the upgrade height:** with a passed plan it fails with
  `BINARY UPDATED BEFORE TRIGGER!`, commits nothing, and the old binary continues
  cleanly. Without any plan the new binary runs normally.
- Gov txs on the localnet use fixed gas (`--gas 400000`): `--gas auto`
  underestimates `MsgVote`.

## Mainnet state

- Binary: release v2.0.0, sha256
  `4df5db896514dc9795173274ec745dc73b630c90082960b96aad75b508b99bba` (static).
  Upgrade `v2` applied at height 10273674.
- `genesis.json` sha256
  `e4c22a18aa3a9577fa0565785bc6dfe1648a43f47c0e6bbcb5f236a6f635f9b0`, identical to
  `genesis/mainnet/config/genesis.json` on `main` (last commit `9f506bd`).
- Module versions (`q upgrade module-versions`, 30 modules; the JSON output omits
  version 0), stored in `scripts/mainnet-module-versions.json`, unchanged by `v2`
  (checked again on 2026-12-07):
  06-solomachine 0, 07-tendermint 0, runtime 0, auth 5, authz 2, bank 4,
  capability 1, circuit 1, consensus 1, crisis 2, distribution 3, evidence 1,
  feegrant 2, feeibc 2, genutil 1, gov 5, group 2, ibc 6, interchainaccounts 3,
  medasdigital 1, mint 2, nft 1, params 1, slashing 4, staking 5, tokenfactory 1,
  transfer 5, upgrade 2, vesting 1, wasm 4.
  `upgrade-test.sh` checks the old localnet against this list exactly before the
  upgrade.

## Rules

- Never work on `main`. Use feature branches.
- No transactions against mainnet or public RPCs. No real keys. Do not touch keyring
  files outside `./.localnet`.
- Never edit generated files (`*.pb.go`, `*.pulsar.go`, `*.pb.gw.go`) by hand; regenerate them.
- Changes to consensus-relevant code (anything that changes state transitions or
  app hash) only when explicitly asked for, and always together with an upgrade plan.
- If something is unclear or a decision is pending, stop and ask instead of guessing.
- Small, traceable commits with meaningful messages. Commit as soon as an
  intermediate step works (not only at the end of a task), so there is always a
  known good state to return to, especially for upgrade or consensus code.
- Do not set tags and do not commit binaries. Releases go through git tags and
  GitHub Releases, not the `binaries/` directory.
- The repository is public. Commit messages and PR texts contain no Claude
  attribution at all: no `Co-Authored-By` lines, no `Claude-Session:` links, no
  "Generated with Claude Code".
- Internal details (infrastructure, validator setup, advisory details before an
  upgrade) belong in `CLAUDE.local.md` or `docs/upgrades/*-advisories.md`, which
  are gitignored, never in versioned files or commit messages.
