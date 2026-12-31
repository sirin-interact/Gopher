# Packet checks

Run from the repository root with the Go version in `go.mod`. The bridge,
plugin and codec suites also need JDK 25. Build the command to preserve its
exit codes. Every `-out` path must be new. Without `-out`, JSON goes to stdout.

```sh
mkdir -p bin
go build -o ./bin/packetcheck ./tools/packetcheck
./bin/packetcheck -suite core,bridge -out bin/public.json
```

| Exit | Status | Meaning |
| --- | --- | --- |
| 0 | PASS | All required checks in the selected suites ran and passed. |
| 1 | FAIL | A build, test, observation or comparison failed. |
| 2 | INCOMPLETE | Required inputs, results or comparable evidence are missing, or the invocation is invalid. |

A failure takes precedence over incomplete evidence. Check the top-level
`status` and `problems` even if every individual test passed. A changed
recipient digest, for example, fails the comparison between two successful
runs. Keep separate reports for separate attempts.

## Selecting tests

- `core` is the default. It covers framing, compression, the login format
  switch, the plugin ring, inbound waits, chunk lifetimes, TCP output and
  capture round trips. These tests need no game files.
- `bridge` builds the host and reruns selected JUnit classes. It checks
  pipeline changes, chunk ownership, scheduling and record ordering. Use
  `-offline` after populating the Gradle cache. This flag only affects Gradle.
- `plugins` includes `bridge`. It runs ProtocolLib on every supported game
  version, Rush on the oldest and newest, and a Snoop callback test on the
  newest. Use trusted local plugin files. The command selects the freshly
  built host even if `GOPHER_HOST_JAR` is set.
- `codec` shows packets to the game's own codecs, for every supported
  version. `TestEveryMessage` and `TestEveryAnswer` have an example of each
  packet that the server sends and of each packet that a client sends while
  it plays, `TestArrivals` those of the login, and `TestSession` lets a bot
  play. `TestFaultsAreNoticed` and `TestWrongConfigurations` check the check.
  This is a separate suite with separate inputs.
- `load` opts into the long TCP test described below. Run it on an idle
  machine, separately from builds and other tests.

The required names live in [suites.go](suites.go) and [bridge.go](bridge.go).
Update them when renaming a test. The command checks each Go package, parent
and leaf from a fresh `go test -count=1 -json` stream. It also checks the
Gradle exit code and the new JUnit XML. Missing, skipped or duplicate
required tests prevent a pass. Ordinary `go test` still allows tests without
local game files to skip. Public CI runs `core,bridge` and saves its JSON.

## Local inputs

Use absolute paths. Keep game files, plugins and private logs out of the
repository. The plugin tests need the following for each version `v` returned
by `provision.Versions()`.

| Variable | Contents |
| --- | --- |
| `GOPHER_CACHE` | A prepared `.gopher/cache` with `packs`, `server` and `libraries`. Include the pack, its `.gvpd` bundle and the bundle checksum. |
| `GOPHER_INSIDERS` | `<v>/protocollib.jar` or the fallback `protocollib.jar` at the root. |

For `codec`, provide the inputs used by [conformance](../../conformance/conformance_test.go).

| Variable | Contents |
| --- | --- |
| `GOPHER_MOJANG` | `<v>/server.jar` and `1.21.11/server_mappings.txt` |
| `GOPHER_CLIENTS` | `client-<v>.jar` with official names for 1.21.11 |
| `GOPHER_PACK_DIR` | `<v>.gvp` and `<v>.gvpd` |

## Comparing revisions

Use the same checks and fixtures in both checkouts. Run the first command
on the reference build and the second on the candidate. Put the reports
where both checkouts can access them. First repeat the reference run to
check that the observations are stable.

```sh
./bin/packetcheck -suite core,plugins -out ../reference.json
./bin/packetcheck -suite core,plugins -baseline ../reference.json -out ../candidate.json
```

Comparison requires a passing reference, the same schema, ordered suites,
test names, Go runtime, platform, GOMAXPROCS, Java version and recorded
input digests. The host JAR may change. The plugin suite fingerprints
Snoop, the selected ProtocolLib JARs, packs, prepared server JARs and their
indexes. The downloaded server bundle and the prepared server JAR have
separate keys, `codec/<v>/server` and `plugins/<v>/server`. Regenerate
baselines that used the old `<v>/server` key before comparing these suites.
Keep other dependencies and machine settings fixed. Use clean
commits for reproducible runs. A dirty revision can cover many local edits.

The two bots check the scripted message sequence independently. The Snoop
handler installed through `ctx.pipeline()` must observe `AACDZ`, cancel `C`
and emit `D` twice. Alice must receive `AADDZ` and Bob `AACDZ`. The test
records only scripted clientbound PLAY packets in a temporary GCP1 file.
It reads them back, frames them with a compression threshold of 256 and
decodes one byte at a time. Every packet must match. The report stores
a SHA-256 digest of the ordered, length-prefixed packets for each bot.
The comparison excludes unrelated world traffic and timing-dependent counts.
Use `-v` for raw test logs on stderr and keep these logs private.

The ProtocolLib world must produce both chunk grants and valid echoes, with
eight payload bytes per echo. The end-to-end test server counts successful
grants and live ticket resolutions. A plugin can cancel or duplicate a
packet, so the counts can differ. The normal server build omits the counters.
To exercise delayed, repeated, stale and out-of-order returns against the
FIFO model, run the fuzzer. Nightly CI discovers this target automatically.

```sh
go test -run '^$' -fuzz '^FuzzChunkLifecycle$' -fuzztime 1m ./internal/adapter/rawpipe
```

## Load and latency

```sh
./bin/packetcheck -suite load -out ../load-reference.json
./bin/packetcheck -suite load -baseline ../load-reference.json -out ../load-candidate.json
```

Each plain and encrypted run schedules 400 ticks at 50 ms intervals for
1,000 connections, with 49 frames per tick. The clients read whole ticks
and check one sampled frame per tick. Both paths must complete 400,000
player ticks. The existing budgets are 40 ms for the sending phase p99 and
100 ms for receive delay p99. `late` counts connections with pending output
at tick start. `plannedP99ms` measures arrival against the schedule anchored
at the first tick, so a late start on subsequent ticks remains visible.

With a matching passing load reference, the report includes the percentage
change in planned p99. Optionally set `-max-p99-growth 10` to fail above a
10% increase. Choose the budget before running. Alternate the run order
and repeat on the same hardware and CPU quota before attributing a change
to a revision. A failed or incomplete run cannot serve as a reference.
