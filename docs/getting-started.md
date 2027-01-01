# Getting started

- [Download](#download)
- [New server](#new-server)
- [Moving from Paper, Spigot or vanilla](#moving-from-paper-spigot-or-vanilla)
- [Minecraft version](#minecraft-version)
- [Java](#java)
- [Memory](#memory)

To run Gopher as a service, in Docker or in a panel, read [hosting](hosting.md) after this page.

## Download

Take the file for your system from the [releases](https://github.com/sirin-interact/Gopher/releases). One file is the whole server.

| System | File |
|---|---|
| Linux on x86-64 | `gopher-linux-amd64` |
| Linux on arm64 | `gopher-linux-arm64` |
| Windows on x86-64 | `gopher-windows-amd64.exe` |
| macOS on Apple silicon | `gopher-darwin-arm64` |

You can rename it, for example to `gopher`. On Linux and macOS it needs `chmod +x gopher`.

The programs are not signed. Windows shows "Windows protected your PC": choose *More info*, then *Run anyway*. macOS refuses to open a file from a browser until you run `xattr -d com.apple.quarantine gopher`.
On macOS our tests run every night, but we have not seen a server with players there yet.

To check a download on Linux, put `SHA256SUMS` next to it. The second command needs the [GitHub CLI](https://cli.github.com) and proves that the file was built from this repository.

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify gopher-linux-amd64 --repo sirin-interact/Gopher
```

## New server

1. Put the program into an empty folder. Gopher uses the folder in which you start it.
2. Open a terminal in this folder and start it with `./gopher`, on Windows with `.\gopher.exe` or a double click. It writes `eula.txt` and ends.
3. Read the [Minecraft EULA](https://aka.ms/MinecraftEULA). If you agree, set `eula=true` in `eula.txt`.
4. Start it again. This start downloads the official server from Mojang, about 60 MB, and prepares its data. With plugins it also downloads the libraries they expect. Later starts need none of that.

The server is ready when the console shows `Done`. Type `stop` to end it.

For Minecraft 26.3 and newer the whitelist is on unless `server.properties` has `white-list=false`. Type `whitelist add <name>` in the console, or turn it off.

Players outside of your network need the port 25565 opened in the firewall and forwarded in the router, as with every Minecraft server.

Plugins go into the folder `plugins`. Restart the server after a change.

## Moving from Paper, Spigot or vanilla

1. Stop the old server and copy its whole folder to another place.
2. Put the program into the folder of the server.
3. Start it instead of the jar. The old start line can stay: `./gopher java -Xmx4G -jar paper.jar nogui` works, and `-Xmx4G` is the memory of the plugins.

`eula.txt`, settings, operators, whitelist, bans, worlds and plugins are used as they are.
Before Gopher changes anything in the main world, it copies it to `.gopher/backups`. If the world is from an older version, it is converted, and files in the Linear format of some forks become `.mca` files. Then Gopher writes `.gopher/report.txt`: what has changed, which plugins may have trouble, which of your settings have no effect and how to go back.

The folder `plugins` is in no backup of Gopher. Plugins write to their own files there, so keep your copy from step 1.

[Files, backups and updates](files.md) tells more about worlds of plugins and going back.

## Minecraft version

Gopher runs Minecraft 1.21.11, 26.1.2, 26.2, 26.3 and 26.4.1. It takes the version that saved the world. A world from another version is converted to the next one in this list. A new world gets the newest.

To choose another one, start with `--minecraft 1.21.11` or set the environment variable `GOPHER_MINECRAFT`. The option counts more than the variable. A world that a newer version has saved cannot be opened with an older one.

## Java

Gopher needs Java 25 for the first start, for plugins and for new land, also for Minecraft 1.21.11. It looks in `JAVA_HOME`, in `PATH` and where Java is usually installed.

If it finds none, it downloads a runtime of [Eclipse Temurin](https://adoptium.net) into `.gopher/cache/java`, about 60 MB, and checks its SHA-256 sum. Nothing is installed on the system. `--offline` forbids the download, and `--java <path>` names the Java to use.

## Memory

Gopher looks for the memory limit of its container, or for what is free without one, and divides it by itself. You do not need `-Xmx`.

`-Xmx` in the start line sets the memory of the plugins only. Worlds and players come on top of it. If your value leaves too little for them, Gopher lowers it and says so. `--keep-heap` prevents that.

A server with plugins should have 2 GB or more.
