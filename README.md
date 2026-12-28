<h1 align="center">
  <img src=".github/assets/banner.webp" alt="Gopher" width="100%">
</h1>

[![CI](https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/sirin-interact/Gopher?logo=go&logoColor=white&color=007d9c)](go.mod)
[![License](https://img.shields.io/badge/license-MIT-376591)](LICENSE)

Gopher is a Minecraft: Java Edition server written in Go that runs your existing Bukkit, Spigot and Paper plugins.

The network, the tick loop, the world and the storage are Go. Plugins run unmodified in a JVM next to it and talk to the server through shared memory. One binary covers Minecraft 1.21.11, 26.1.2, 26.2, 26.3 and 26.4.1.

There is no stable release yet. Survival is playable and most plugins we tried do their job, but keep a backup of any world you care about. See [what's missing](#whats-missing).

## Performance

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/paper-dark.svg">
  <img src=".github/assets/paper-light.svg" alt="Median tick time. 100 players: Gopher 3.1 ms, Paper 22.3 ms. 200 players: Gopher 5.0 ms, Paper 36.5 ms">
</picture>

| | Gopher, 100 players | Paper, 100 players | Gopher, 200 players | Paper, 200 players |
|---|---:|---:|---:|---:|
| Median tick | 3.1 ms | 22.3 ms | 5.0 ms | 36.5 ms |
| 99th percentile | 4.8 ms | 58.8 ms | 7.9 ms | 169.0 ms |
| Ticks over 50 ms | 0 of 843 | 11 of 846 | 0 of 827 | 61 of 821 |
| CPU cores in use | 0.3 | 4.5 | 0.7 | 5.0 |

Both servers ran Minecraft 26.3 (Paper build 278, 10 GB heap, Aikar's flags) on a flat world with 300 to 400 mobs, view distance 10. The players are bots that walk, dig, build, chat and fight around spawn. Each server had eight E-cores of an i9-14900K to itself, 45 seconds to warm up, and was then measured for 40 seconds. Gopher needed 127 and 172 MB of memory.

This is a single benchmark with everybody crowded at spawn, on slow cores. Paper also simulates things that Gopher [doesn't have yet](#whats-missing).

Gopher on its own, Minecraft 26.4.1, with the bots on the same eight cores and all logins included:

| Players | Median tick | 99th percentile | Ticks over 50 ms | Memory | Traffic per player |
|---:|---:|---:|---:|---:|---:|
| 100 | 2.5 ms | 5.5 ms | 0 of 2,054 | 215 MB | 26 KB/s |
| 300 | 6.4 ms | 13.3 ms | 0 of 2,280 | 323 MB | 49 KB/s |
| 500 | 9.7 ms | 20.0 ms | 1 of 2,510 | 473 MB | 71 KB/s |
| 1,000 | 15.6 ms | 45.3 ms | 15 of 3,008 | 770 MB | 123 KB/s |

On generated terrain, 100 players spread out came to 3.0 ms, 99th percentile 6.0 ms. With twelve plugins installed it was 3.6 ms, with spikes up to 290 ms while everybody logged in.

To try it on your hardware, start a server with `online-mode=false` and run the bots:

```sh
go run ./tools/bots -pack .gopher/cache/packs/<file>.gvp -addr 127.0.0.1:25565 -count 500 -time 2m
```

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/processes-dark.svg">
  <img src=".github/assets/processes-light.svg" alt="The Go process with network, tick loop, world and storage, connected to a plugin JVM through shared memory and to a terrain JVM through a socket">
</picture>

### A tick uses all cores without locks

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/tick-dark.svg">
  <img src=".github/assets/tick-light.svg" alt="Phases of a tick: input, plugins and serial on one core, compute and apply on all cores, commit on one core, light and publish on all cores">
</picture>

During `compute` nobody may write to the world. Mobs, redstone, fluids and random ticks run in parallel, read the same frozen state and record what they want to change. `apply` then carries out the changes that stay inside one region, again in parallel. Whatever crosses a region border, or has a plugin listening for it, goes through `commit` one after the other, and the plugin's event fires first.

The outcome does not depend on the number of cores. Tests run the same scene with different numbers of workers and compare the result.

### Blocks stay out of the garbage collector's way

A chunk section takes 1 to 8 KB depending on how many kinds of blocks it holds, and nothing if they are all the same. Sections live in an arena that Go's garbage collector never scans. A freed slot is reused only once no reader can be left.

### Packets are built once

When 300 players see a zombie move, the packet is encoded once and the same bytes go to all 300. Compressed chunks are cached. A connection is written once per tick, and AES encrypts eight connections at a time.

### Plugins see a Paper server

The plugin host downloads the real `paper-api` for your Minecraft version and generates the classes behind its interfaces at startup, so one host serves five API versions. Old plugins are adapted while they load, back to the material names from before 1.13.

With a warm JVM, an event takes about 0.4 µs to a plugin and back, and a call from a plugin into the server 0.3 µs. Block reads take 4 ns, because the JVM keeps copies of the chunk sections it reads. Events that no plugin listens to are never sent.

If a plugin freezes or crashes the JVM, Gopher saves the world, disconnects the players with a message, starts a new plugin host and lets them back in.

Plugins that use `net.minecraft` or hook into Netty, such as ProtocolLib, ViaVersion and TAB, get the original classes from Mojang's server file on your machine. Packets take the detour through the JVM only while such a plugin is installed.

### New Minecraft versions are mostly data

Blocks, items, recipes, loot tables, packet IDs and collision shapes are not in this repository. On the first start Gopher reads them from the official server and keeps them as a compact pack. A new version needs code only where a packet layout or a game mechanic changed. A conformance test then feeds our packets to Mojang's own decoders.

Terrain works the same way: Mojang's generator runs in a second JVM that exits when there is nothing to do. It also upgrades chunks from older versions.

## Plugins

We ran 67 popular plugins on a real server and had bots use them: buy from a shop, roll back griefing, log in, claim land. 49 work, 6 work in part, 12 don't.

| | Working |
|---|---|
| Permissions, economy, chat | LuckPerms, Vault, EssentialsX, PlaceholderAPI, PlayerPoints, CarbonChat, LPC, InteractiveChat |
| Protection, moderation | WorldGuard, GriefPrevention, Towny, CoreProtect, LibertyBans, AuthMe, Grimac |
| Building, worlds | WorldEdit, Multiverse-Core, Chunky, HuskHomes |
| Gameplay | Skript, AuraSkills, LevelledMobs, SmartSpawner, LifeStealZ, QuickShop, ChestShop, CrazyCrates, DeluxeMenus, Parkour |
| Packets, display | ProtocolLib, PacketEvents, ViaVersion, TAB, FancyNpcs, FancyHolograms, NBT-API, SimpleScore |
| Other | Geyser, DiscordSRV, Simple Voice Chat, SkinsRestorer, Votifier, Plan, MiniMOTD |

- In part: BentoBox, BlueMap, CrateReloaded, ScreamingBedWars, VeinMiner, zMenu
- Not yet: FastAsyncWorldEdit, InvSee++, GSit, Orebfuscator, BedrockParity
- Abandoned, or without a release for 26.4.1: DecentHolograms, BedWars1058, EzChestShop, Themis, ZNPCsPlus, Novaconomy, ServerUtils

The bots check what a plugin is mainly used for, not every setting. If yours misbehaves, open an issue with its name and version.

## Getting started

Building needs Go 1.26 and JDK 25, running needs Java 25.

```sh
git clone https://github.com/sirin-interact/Gopher.git
cd Gopher
packaging/build.sh dev
```

Take the binary for your system from `dist` and start it in an empty folder. It writes `eula.txt` and exits. If you agree to the [Minecraft EULA](https://aka.ms/MinecraftEULA), set `eula=true` and start it again. That start downloads the official server from Mojang and prepares its data.

- The whitelist is on by default, as in Minecraft 26.4.1. `white-list=false` in `server.properties` lets everybody in.
- `gopher --minecraft 1.21.11` creates a world for another version. Existing worlds start with the version that saved them.
- Plugins go into `plugins`.

[packaging](packaging/README.md) has a systemd unit, a Dockerfile and a Pterodactyl egg.

### Moving from Paper

Copy the binary into the server folder and start it instead of the jar. `-Xmx4G -jar paper.jar nogui` can stay in the start line. This works for Paper, Spigot, CraftBukkit and vanilla.

The first start copies the world to `.gopher/backups`, converts it if necessary, and writes `.gopher/report.txt` with what changed, which plugins and settings won't work, and how to go back.

## What's missing

- Raids, the wither and the dragon fight, fishing, and the AI of some mobs
- Item frames, armor stands, leads and minecarts with chests are being merged ([#69](https://github.com/sirin-interact/Gopher/pull/69), [#70](https://github.com/sirin-interact/Gopher/pull/70))
- `/execute`, `/data`, `/loot`, `/function` and advancements
- `spawn-protection` is not enforced yet
- Plugins that need `net.minecraft` load on 26.4.1 only
- macOS builds exist but are barely tested

## Development

```sh
go test ./...
cd bridge && ./gradlew build
```

| Folder | |
|---|---|
| `internal/domain` | The rules of the game, without dependencies |
| `internal/app` | Tick loop, simulation, sessions, plugin API |
| `internal/adapter` | Protocol, network, region files, plugin host, version packs |
| `internal/platform` | Memory arena, shared memory, worker pools |
| `bridge` | The Java side: plugin host, terrain helper, data extractor |
| `tools/bots` | The load test client |

`domain` can't import `app`, and `app` can't import `adapter`; [a test](internal/arch/arch_test.go) checks that. The calls between Go and Java are declared in [`bridge.idl`](bridge/idl/bridge.idl), and both sides are generated from it.

## License

[MIT](LICENSE). Gopher is not affiliated with Mojang, Microsoft or PaperMC, and contains no code from Minecraft, Paper, Spigot or CraftBukkit.
