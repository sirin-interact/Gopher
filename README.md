<h1 align="center">
  <img src=".github/assets/banner.webp" alt="Gopher" width="100%">
</h1>

[![CI](https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/sirin-interact/Gopher?logo=go&logoColor=white&color=007d9c)](go.mod)
[![License](https://img.shields.io/badge/license-MIT-376591)](LICENSE)

Gopher is a Minecraft: Java Edition server written in Go that runs existing Bukkit, Spigot and Paper plugins.

The network, the tick loop, the world and the storage are Go. Plugins run unmodified in a JVM next to it and talk to the server through shared memory. One binary covers Minecraft 1.21.11, 26.1.2, 26.2, 26.3 and 26.4.1.

There is no stable release yet. All of survival is there, from villages and raids to the wither and the dragon, and most plugins that we tried do their job. Keep a backup of any world you care about.

## Performance

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/paper-dark.svg">
  <img src=".github/assets/paper-light.svg" alt="Median tick time. 100 players: Gopher 0.7 ms, Paper 6.2 ms. 300 players: Gopher 1.5 ms, Paper 44.9 ms. 500 players: Gopher 2.3 ms, Paper 75.2 ms. A tick must stay below 50 ms.">
</picture>

| Players | Server | Median tick | 99th percentile | Slowest | Ticks per second | CPU cores in use |
|---:|---|---:|---:|---:|---:|---:|
| 100 | Gopher | 0.7 ms | 1.2 ms | 1.5 ms | 20.0 | 0.2 |
| | Paper | 6.2 ms | 9.2 ms | 10.7 ms | 20.0 | 0.7 |
| 300 | Gopher | 1.5 ms | 1.9 ms | 2.0 ms | 20.0 | 0.4 |
| | Paper | 44.9 ms | 129.7 ms | 171.3 ms | 19.2 | 4.6 |
| 500 | Gopher | 2.3 ms | 3.0 ms | 3.9 ms | 20.0 | 0.6 |
| | Paper | 75.2 ms | 984.3 ms | 2,667.5 ms | 4.1 | 5.4 |

Measured with Minecraft 26.3 and Paper build 278, one server after the other on a Ryzen 9 9950X with all 16 cores, while bots walked, dug, built, chatted and fought near the spawn of a flat world. [Performance](docs/performance.md) has the exact conditions, runs with more players, with plugins and on generated terrain, and how to repeat them.

## Architecture

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/overview-dark.svg">
  <img src=".github/assets/overview-light.svg" alt="One Go process holds the network, the tick engine, the world and the storage. The plugin host, a JVM, is connected by pairs of ring buffers in shared memory. A second JVM, connected by a loopback socket, runs Mojang's terrain generator.">
</picture>

Blocks, entities, inventories and players live in the Go process. The JVM with the plugins reads the blocks, biomes and light of the loaded chunks where they are, works with copies of other things and asks for the rest. Without plugins and on finished land, the server is a single process.

### Tick engine

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/tick-dark.svg">
  <img src=".github/assets/tick-light.svg" alt="One tick on a machine with n hardware threads. Input, plugins, serial, commit and end run on one goroutine. Compute, apply, light and publish run on three quarters of the threads. The last quarter loads, decodes, lights and saves chunks while the tick runs, and packets are sent after publish.">
</picture>

Three quarters of the hardware threads belong to the phases of the tick and one quarter to background work: 6 and 2 of 8, 24 and 8 of 32, 48 and 16 of 64.

**The world is read-only while it is computed.** Every entity has its position and speed twice, now and next. Workers read the current ones of everybody and write only the next ones of the entity at hand, so a mob sees its neighbours where they were when the phase began. What a worker wants to change elsewhere it writes down as an *intent*: damage, a spawn, a move into another chunk. `commit` carries the intents out in a fixed order, first the spawns, then what entities do, each by dimension, region and chunk. It checks every one again, because the block or the mob may be gone by then. There are no locks around entities and no rollbacks.

**The number of threads does not change the game.** Random numbers in parallel code come from the tick, the chunk or the entity, never from a shared generator, and path finding has a budget in places looked at, not in time. Tests run the same scene of mobs, items, arrows and boats with 1, 2, 4 and 8 workers and compare a hash of every entity at the end.

**Expensive regions go first.** Work is handed out in regions of 4×4 chunks. The engine remembers what each one has cost, starts with the most expensive and splits those that would hold up the others into single chunks. Several workers can share one crowded chunk, 32 entities at a time. A phase with less than 30 µs of work stays on one thread, since waking the others would take longer.

**Players join between ticks.** Their chunks and data are read in the background. The join itself, with the handlers of plugins, runs in the time that is left before the next tick. If there is none, somebody still gets in every tick or two.

Redstone, fluids, pistons and hoppers take their turns one after the other, as their order is part of the game. When many blocks are due in a tick, workers look ahead for them: where water and lava flow, what fire can reach, whether farmland has water, what a piston pushes. The tick goroutine checks each answer again when the block has its turn, and makes all changes itself. The workers do not look ahead while a plugin listens to `BlockPhysicsEvent`. A listener of `BlockRedstoneEvent` stops it for pistons, one of `FluidLevelChangeEvent` for water and lava. Hoppers, furnaces, campfires and other machines without anything to do sleep until a container or block that they look at changes, or something comes by.

### Memory

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/memory-dark.svg">
  <img src=".github/assets/memory-light.svg" alt="Memory of a chunk section: a 32-byte header with four 32-bit references points into slabs of 2 MiB outside of the Go heap. Blocks take nothing, 2,112, 5,120 or 8,192 bytes, light 2,048 bytes for sky and for blocks.">
</picture>

The arrays for blocks, light and biomes grow with every loaded chunk, and the garbage collector never sees them. They live in an arena of 2 MiB slabs that Gopher takes from the system itself, with `mmap` or `VirtualAlloc` and without cgo. With plugins on Linux and macOS it is a file without a name that the plugin JVM maps as well, and can only read. A section refers to its data by 32-bit numbers, so there is nothing for the collector to follow. Once a minute every loaded chunk has its turn, and sections that need less than before move to smaller slots.

Freeing a slot only marks it. Marked slots become available at the end of the tick, when every worker is done, so no worker reads a slot that already holds something else; the plugin JVM notices it by the version of the section. Slab 0 never gets memory: a read through an empty reference faults, and the fault becomes a panic that saves the world.

Reading a block is a hash, a header and one or two array accesses, without a lock. On quiet ticks the engine, publishing, light, the moves of mobs and items and the sending of packets allocate nothing, and tests fail if one of them starts to.

At the start Gopher looks for the memory limit of the container, or for what is free without one, and divides it between the Java processes, the arena and the Go heap. Go's own limit follows the arena slab by slab, so the collector works harder before the system runs out. `-Xmx` in the start line is the heap of the plugins; worlds and players come on top.

### Network

Each connection has one goroutine that reads, decrypts, checks the packet rate and decodes. The tick then takes finished messages out of an inbox.

On the way out, the changes of a chunk in a tick are encoded once into one buffer: changed blocks, then its entities, those visible from farthest away first. A player who is farther off gets a shorter piece of the same bytes. Compressed chunks are kept and shared by all players until they change.

With `online-mode=true` every player's bytes are then encrypted. Minecraft uses AES in CFB8 mode, which needs a whole AES operation for every single byte, each depending on the one before, so a connection cannot be split up. On amd64 hand-written assembly interleaves eight connections instead, or sixteen on a CPU with VAES, and keeps the AES unit busy that way. Decryption has no such chain: a byte needs only the cipher text before it, so what a client sends is decrypted eight or sixteen bytes at a time.

A connection normally gets one write per tick. The tick does not wait for it: a few goroutines, shared by all connections, send as soon as publishing is done. With encryption they take the next connection as soon as one of the eight or sixteen is finished, and what many players get is read from one shared copy.

A client that does not keep up gets no new chunks above 256 KiB of backlog. As on Paper it may take up to 30 seconds to answer a keep-alive, which waits behind everything else. It has to go earlier when more than 32 MiB wait for it, or 256 MiB for all slow clients together. Keep-alives are independent of the tick, so a slow tick costs nobody the connection.

### Plugins

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/event-dark.svg">
  <img src=".github/assets/event-light.svg" alt="A block break travels to a plugin and back: the server checks a bit, writes a record into the ring, the JVM runs the handlers, blocks are read from the memory of the worlds, other calls go back through the ring, and the answer holds only what the plugins have changed.">
</picture>

Both processes map a region of shared memory. It has a small control area and 23 MiB for pairs of ring buffers, one ring for each direction:

| Channel | Size | Used by |
|---|---|---|
| main | 1 MiB each way | the tick goroutine and the server thread of the JVM, without any lock |
| async | 1 MiB down, 4 MiB up | all other threads of plugins, chat, server list pings |
| packets | 1 MiB each way for each of up to eight threads | packets that plugins read or change, untouched unless a plugin uses server internals |

On the main channel the side that waits first spins, usually for up to 200 µs, and then sleeps. Only a sleeping side is woken through the kernel, with one byte over a socket. While both sides are awake, an event there and back takes 0.2 to 0.4 µs and a call into the server 0.2 µs, measured on the machine above without Bukkit on top.

The calls and events of the bridge, more than 600 together, are declared in [`bridge.idl`](bridge/idl/bridge.idl), and the code that packs and unpacks them is generated from it for both sides.

- **Events that nobody listens to stay in Go.** The JVM keeps one bit per event in shared memory, and the server looks at it before it builds an event. Vehicles that hit a block and vehicles that hit an entity have a bit each, although Bukkit keeps their handlers in one list.
- **Workers check each move.** A jump listener only holds up a mob that actually jumps, and a listener of `PlayerMoveEvent` only players who have gone or turned far enough for an event. Workers do all other moves within a chunk, unless a plugin listens to `EntityMoveEvent`, which comes for every mob that moves. The tick goroutine asks the JVM about the rest in order and honours cancellations and changes of destination.
- **Blocks are read where they are.** The JVM has the memory of the worlds mapped and finds the loaded chunks in a directory in front of them. Every section has a version there that changes with every write, so a read that got in its way notices that and looks again. Without Bukkit on top, a block, its light or its biome takes about 10 ns on every thread of a plugin, without a lock. Only what is not loaded, or is being rewritten at that very moment, is asked for.
- **Repeated questions stay in the JVM.** A section that a plugin reads a lot is copied. Counters in shared memory go up with every change, and a read compares them before it uses the copy, which takes a few nanoseconds. On Windows, where the JVM cannot map the worlds, it gets such a copy from the server at the second read in a tick. The inventory of a player and the list of players in a world work the same way. The world and the ping of each player lie in shared memory themselves, and what a plugin has read about a mob counts until something can have changed.
- **The API comes from Paper.** Plugins link against the `paper-api` jar of your Minecraft version. The classes that connect its interfaces to our code are written as bytecode when they are first used, with the class file API of the JDK, so one plugin host serves five versions of the API. The log names methods and events that a plugin uses and Gopher does not have.
- **Old plugins are adapted while they load.** Every jar is compared with the API, and calls that no longer fit are rewritten. Plugins from before 1.13 can go on using the old material names. On 1.21.11, plugins built against the names of Spigot are translated as on Paper; the names come from the server jar that Paper left in `versions`, or that you put into `.gopher/names`.
- **Server internals exist when they are asked for.** ProtocolLib, ViaVersion or TAB reach for `net.minecraft`. If a jar needs that, the classes of Mojang's server jar on your machine are loaded, and what Paper adds to them is patched in. The server object that plugins find never ran; it holds what they usually read there, filled in from the Go side.
- **Packets pass through the JVM only if a plugin hooks into them,** for one connection or for all. With listeners of ProtocolLib only the types of packets that they ask for go there, and a few that the JVM always has to follow, such as clicks in windows. The packets of a player keep their order, also when some of them go past the JVM. A handler that a plugin puts into the Netty pipeline of a player gets every packet in the directions that it handles. Packets that come back unchanged can go out as they were compressed before, and the bytes of a chunk are copied only when a plugin changes them or takes them out as an array. Half as many threads as the machine has, between one and eight, run these hooks. Each player stays on one of them, so a hook that hangs holds up only the players on its thread.

### New land

New land comes from Mojang's own generator, which runs in a second JVM and is connected by a loopback socket. This process also upgrades chunks that older versions have saved. It starts when there is work. If the last run of the server has made land and there is enough memory, it starts as soon as a player joins. It may take 0.7 to 3.4 GiB of memory, depending on the size of the server, and ends after five minutes without work, or after one where memory is short. Chunks that are only begun at the edge of the explored land go into the region files when the server stops, so Minecraft and Paper go on with them.

Some time after the first new land, Gopher has Java write the classes of the generator into a file in the form in which it can load them quickly. With that, a player who teleports into new land right after a start can move after 2.8 s instead of 4.9 s on 26.4.1, and after 3.5 s instead of 5.0 s on 1.21.11. These are medians of three runs on Linux, on 8 of the 32 threads of a Ryzen 9 9950X that did other work as well. So far we have tried it with Java on Linux x86-64 only. Where Java does not take the file, the generator starts without it.

### Storage

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/save-dark.svg">
  <img src=".github/assets/save-light.svg" alt="Saving a chunk: the tick goroutine copies it at the end of a tick, a worker compresses it, new data goes to free sectors, fsync, the table is changed, fsync, and only then the old sectors are free. The two fsyncs need sync-chunk-writes, which is on by default.">
</picture>

Worlds stay in the format of Minecraft and Paper, and data that Gopher does not know is written back as it was. There is no tick in which everything is saved: autosave looks at an even share of the chunks in every tick and stops after about 1 ms. The tick only copies a chunk; compression and disk are left to the background.

When the server stops, up to 128 chunks go into a region file at once, compressed on all processors. In tests on 26.4.1 with 100 players all over a world, it waited for the disk a few hundred times instead of thousands. With less than 256 MiB free it is eight at a time, because old chunks keep their room until the new ones are there. Chunks that the disk has as they are, with the same entities, are not written again.

### Minecraft versions

Blocks, items, recipes, loot tables and collision shapes are not in this repository. On the first start Gopher downloads the official server, or takes it from Paper's `cache`, loads its registries in a JVM and writes them, with the data files of the game, into a *version pack* of 11 to 13 MB. Later starts read it in a fraction of a second.

The pack also holds a fingerprint for the layout of every packet, item component, particle and metadata type, 559 for 26.4.1. At each start they are compared with the ones that the code was written for. A layout that has changed stops the start with its name, instead of disconnecting players later.

All five versions share one codec. A layout is registered under the first protocol that uses it, and later versions add only what is different: 1.21.11 brings 114 encoders and 63 decoders, the four versions after it 31 and 9 more.

### When something goes wrong

| | |
|---|---|
| A plugin hangs | After 10 s the console names plugin and event and prints the stacks of the JVM. After 60 s the JVM is ended. |
| The plugin JVM dies | From that moment events count as cancelled, so nobody slips past a protection plugin. What players have put into the windows of plugins goes back to them. Gopher saves, disconnects the players with a message, starts a new JVM and lets them in again. The third time within ten minutes it stops. |
| The server panics | It writes a report, disables the plugins, saves players and worlds and exits. |
| `kill -9` or power loss | Every chunk has its old or its new blocks. What changed since the last autosave is lost. For power loss this needs `sync-chunk-writes=true`, the default. |
| The disk fails | Chunks that cannot be written stay in memory and are tried again every ten seconds. Until that works no new land is made. |
| A chunk is damaged | Players see a gap there. It is never saved, so its data stays as it was. |
| Memory runs short | Above 90 % of the memory for chunks no more are loaded, except those a plugin waits for, and chunks that nobody needs leave at once. |

### Code

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/layers-dark.svg">
  <img src=".github/assets/layers-light.svg" alt="Layers of the code: platform and domain at the bottom, app above them with ports, adapters outside, and only cmd/gopher knows all of them.">
</picture>

[A test](internal/arch/arch_test.go) checks which of our packages may import which, and allows `unsafe` in nine of them only.

Every change is tested on Linux and Windows, and on Linux once more with the race detector and with the arena in ordinary memory, so that the detector sees block data as well. Every night the tests also run on macOS and arm64, more than 70 fuzz targets for ten minutes each, and the plugin bridge for half an hour with 32 threads that call the server at once. Before larger merges we run by hand what needs files of Minecraft or Paper:

- an example of every packet, chunks, a login and a session of a bot, decoded and encoded again by the classes of Mojang's client and server, for all five versions
- 246 scenes that bots play on the official server or Paper and on Gopher, comparing what the clients receive
- worlds with one of everything that the game knows, taken from Paper to Gopher and back, compared field by field
- light computed anew for worlds that Minecraft has saved, compared level by level
- the end-to-end tests with bots and plugins once more, with the race detector in the server

## Plugins

We put 343 plugins on Gopher, among them many of the most popular ones, and had bots use them: buy from a shop, roll back griefing, log in, claim land. Where something looked wrong we tried the same on Paper.

| | |
|---|---:|
| Work | 288 |
| Work in part | 15 |
| Start, but the bots lacked something to try them, such as a proxy or a mod | 13 |
| Do not work | 27 |

More than half of those that do not work fail on Paper as well or have no release for these versions. [All of them by name](docs/plugin-list.md), with what is wrong. Some that work:

| | |
|---|---|
| Permissions, economy, chat | LuckPerms, VaultUnlocked, EssentialsX, PlaceholderAPI, PlayerPoints, CarbonChat, LPC, InteractiveChat |
| Protection, moderation | WorldGuard, GriefPrevention, Towny, CoreProtect, LibertyBans, AuthMe, GrimAC, Orebfuscator |
| Building, worlds | WorldEdit, FastAsyncWorldEdit, Multiverse-Core, Chunky, HuskHomes |
| Gameplay | Skript, AuraSkills, LevelledMobs, SmartSpawner, LifeStealZ, QuickShop-Hikari, ChestShop, CrazyCrates, DeluxeMenus, zMenu, GSit, InvSee++, Parkour, ScreamingBedWars, BentoBox, VeinMiner |
| Packets, display | ProtocolLib, PacketEvents, ViaVersion, TAB, FancyNpcs, FancyHolograms, NBT-API, SimpleScore |
| Other | Geyser, Floodgate, BedrockParity, DiscordSRV, Simple Voice Chat, SkinsRestorer, AzuVotifier, Plan, MiniMOTD, BlueMap, Dynmap-CE |

The bots check what a plugin is mainly used for, not every setting. If yours misbehaves, open an issue with its name and version.

## Getting started

Take the binary for your system from the [releases](https://github.com/sirin-interact/Gopher/releases), or [build it](#development), and start it in an empty folder. It writes `eula.txt` and exits. If you agree to the [Minecraft EULA](https://aka.ms/MinecraftEULA), set `eula=true` and start it again. That start downloads the official server from Mojang and prepares its data. It also downloads Java 25 if your machine has none.

- From Minecraft 26.3 on the whitelist is on by default. `white-list=false` in `server.properties` lets everybody in.
- `gopher --minecraft 1.21.11` creates a world for another version. An existing world starts with the version that saved it, or is converted to the next one that Gopher has.
- Plugins go into `plugins`.

| | |
|---|---|
| [Getting started](docs/getting-started.md) | Download, first start, moving from Paper, Java, memory |
| [Hosting](docs/hosting.md) | systemd, Windows service, Docker, Pterodactyl, other panels |
| [Settings and commands](docs/settings.md) | What differs from Paper, options, permissions, proxies |
| [Files, backups and updates](docs/files.md) | What is in `.gopher`, going back, new versions, servers without internet |
| [Troubleshooting](docs/troubleshooting.md) | Messages in the log and what to do |
| [For authors of plugins](docs/plugins.md) | What of the API and of server internals is there, how to test |

### Moving from Paper

Copy the binary into the server folder and start it instead of the jar. `-Xmx4G -jar paper.jar nogui` can stay in the start line. This works for Paper, Spigot, CraftBukkit and vanilla.

The first start copies the main world and the settings to `.gopher/backups`, converts the world if necessary, and writes `.gopher/report.txt`: what changed, which plugins may have trouble, which settings have no effect, and how to go back. Worlds of plugins such as Multiverse are copied and converted when the plugin opens them. The folder `plugins` is in none of these backups, so copy it yourself.

## Development

Building needs Go 1.26 and JDK 25. The binaries for all systems end up in `dist`.

```sh
git clone https://github.com/sirin-interact/Gopher.git
cd Gopher
packaging/build.sh dev
```

[CONTRIBUTING](CONTRIBUTING.md) tells how to run the tests and what a change needs.

| Folder | |
|---|---|
| `cmd/gopher` | The server |
| `internal` | [Layers](#code) of the Go side |
| `bridge` | The Java side: plugin host, terrain helper, data extractor, and the declaration of all calls between Go and Java |
| `tools/bots` | Bots for load tests, and for playing the same scenes on two servers |
| `tools/packetcheck` | Runs the tests of packets and of the bridge, and compares two builds |
| `conformance` | Checks our packets with the classes of Minecraft |
| `packaging` | Release builds, systemd, container, Pterodactyl |

## License

[MIT](LICENSE). Gopher is not affiliated with Mojang, Microsoft or PaperMC, and contains no code from Minecraft, Paper, Spigot or CraftBukkit.
