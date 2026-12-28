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
> **Early development.** Gopher starts a server for Minecraft 1.21.11, 26.1.2, 26.2, 26.3 or 26.4.1 on which players can walk, chat, build with simple blocks and use commands.
> New worlds are flat, most of the game is still missing, and it doesn't load plugins yet.

## Try the server

Install [Go 1.26.1 or later](https://go.dev/dl/) and Java 25 or later, and build the executable in the repository root.

```sh
go build ./cmd/gopher
```

Run it in an empty folder. It stops and asks you to agree to the [Minecraft EULA](https://aka.ms/MinecraftEULA) in `eula.txt`.
The next start downloads the original server from Mojang, reads its data with Java, and opens the server. Type `stop` to save the world and end it.

A new world is for 26.4.1 unless you choose another version, for example with `gopher --minecraft 1.21.11`. After that, Gopher runs the version that saved the world.
It doesn't convert worlds between versions yet.

## Build and test

```sh
go build ./cmd/gopher
go test ./...
go vet ./...
```

The executable is named `gopher` (`gopher.exe` on Windows).
The [CI workflow](.github/workflows/ci.yml) builds the CLI for Linux (amd64, arm64), Windows (amd64), and macOS (arm64).

---

<p align="center">
  <a href=".github/assets/gopher.png"><img src=".github/assets/server-icon.png" width="64" height="64" alt="A cyan gopher peeking out of a steel bucket"></a><br>
  <a href=".github/assets/gopher.png">Project icon (512×512)</a> ·
  <a href=".github/assets/server-icon.png">Server icon (64×64)</a>
</p>

<p align="center">
  <sub>Licensed under the <a href="LICENSE">MIT License</a>. Gopher is not affiliated with Mojang, Microsoft, or PaperMC.</sub>
</p>
