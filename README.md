<h1 align="center">
  <img src=".github/assets/banner.webp" alt="Gopher" width="100%">
</h1>

<p align="center">
  <strong>A Go server core for Minecraft: Java Edition</strong>
</p>

<p align="center">
  <a href="https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml"><img src="https://github.com/sirin-interact/Gopher/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI on main"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/sirin-interact/Gopher?logo=go&amp;logoColor=white&amp;color=007d9c" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-376591" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#try-the-server">Quick start</a> ·
  <a href="#build-and-test">Build &amp; test</a> ·
  <a href="https://github.com/sirin-interact/Gopher/commits/main/">Recent changes</a>
</p>

> [!IMPORTANT]
> **Early development.** Do not use it for a world you care about yet.
> The server runs Minecraft 1.21.11, 26.1.2, 26.2, 26.3 or 26.4.1. Plugins that need Minecraft's own classes load on 26.4.1 only.

Gopher keeps the world, players and network in Go and runs existing Bukkit, Spigot and Paper plugin jars in a separate Java process.

## Try the server

You need [Go 1.26.1 or later](https://go.dev/dl/) and Java 25.

```sh
go build ./cmd/gopher
./gopher
```

1. The first start creates `eula.txt`. Read the [Minecraft EULA](https://aka.ms/MinecraftEULA) and set `eula=true` if you agree.
2. Start it again. Gopher downloads the official server from Mojang once and prepares its game data on your machine.
3. Join `localhost`. Without `white-list=false` in `server.properties`, only listed players may join.

Gopher runs the version that saved the world. A new world is for 26.4.1 unless you choose another one, for example with `gopher --minecraft 1.21.11`.
Run `gopher --help` for all options.

### Existing servers

Put `gopher` into the folder of a Paper, Spigot, CraftBukkit or vanilla server and start it there instead of the jar. Options such as `-Xmx4G -jar paper.jar nogui` may stay in the start line.

- The first start copies the world to `.gopher/backups` before anything changes. This needs as much free space as the world has. Skip it with `--no-backup` if you have a backup of your own.
- Worlds of versions that Gopher does not run are converted to the next one that it does, as is any world when you choose a newer version with `--minecraft`.
- `.gopher/report.txt` tells what changed, how to go back, and which plugins and settings will not work.

### Worlds

New worlds follow `level-seed`, `level-type`, `generator-settings` and `generate-structures`. The official server file makes the land in a Java process of its own.
That process runs only while there is new land to make or old land to upgrade, and takes up to 1.1 GB meanwhile. Without it, finished land stays playable.

### Plugins

The Java part has to be inside the server. Build it with JDK 25, and then the server with the tag `release`.

```sh
(cd bridge && ./gradlew :host:jar)
cp bridge/host/build/libs/gopher-host.jar cmd/gopher/
go build -tags release ./cmd/gopher
```

Put the jars into `plugins`. The first start downloads the Paper API and its libraries. The log says for every plugin how well it fits.

Some plugins use the classes of the Minecraft server itself or look at the packets of players, for example ProtocolLib, ViaVersion, TAB and FancyNpcs. With Minecraft 26.4.1 they get these classes from the official server on your machine, which makes the start a few seconds longer. With the other versions they do not load. FastAsyncWorldEdit, GSit, InvSee++ and Orebfuscator do not load at all.

### On a server

The folder [packaging](packaging/README.md) has a systemd unit, a Dockerfile and a Pterodactyl egg, with instructions.

## Build and test

```sh
go test ./...
go vet ./...
cd bridge && ./gradlew build
```

`packaging/build.sh <version>` builds the programs for Linux (amd64, arm64), Windows (amd64) and macOS (arm64) with the plugin host inside.
The [CI workflow](.github/workflows/ci.yml) tests on Linux and Windows and starts each of these programs once on its own system.

---

<p align="center">
  <a href=".github/assets/gopher.png"><img src=".github/assets/server-icon.png" width="64" height="64" alt="A cyan gopher peeking out of a steel bucket"></a><br>
  <a href=".github/assets/gopher.png">Project icon (512×512)</a> ·
  <a href=".github/assets/server-icon.png">Server icon (64×64)</a>
</p>

<p align="center">
  <sub>Licensed under the <a href="LICENSE">MIT License</a>. Gopher is not affiliated with Mojang, Microsoft, or PaperMC.</sub>
</p>
