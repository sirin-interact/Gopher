# Run Gopher on a server

- [Get the program](#get-the-program)
- [Linux with systemd](#linux-with-systemd)
- [Docker](#docker)
- [Pterodactyl](#pterodactyl)
- [Other panels](#other-panels)

## Get the program

Take the file for your system from a [release](https://github.com/sirin-interact/Gopher/releases), or build all of them into `dist` with JDK 25 and Go:

```sh
packaging/build.sh dev
```

Check a downloaded file on Linux, and with the [GitHub CLI](https://cli.github.com) also where it was built:

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify gopher-linux-amd64 --repo sirin-interact/Gopher
```

Gopher needs Java 25; a runtime without compiler is enough. It uses the folder in which it starts, which may be empty or that of a Paper server.
Stop Paper first and keep a copy of the folder.

Start it in a terminal, on Linux after `chmod +x gopher-linux-amd64`. macOS is not supported yet.
The first start creates `eula.txt` and ends. Read the [Minecraft EULA](https://aka.ms/MinecraftEULA), set `eula=true` if you agree, and start again.

## Linux with systemd

The unit runs the server in `/srv/minecraft` as the user `minecraft`. In a copy of this repository:

```sh
sudo useradd --system --user-group --home-dir /srv/minecraft minecraft
sudo install -d -o minecraft -g minecraft /srv/minecraft
sudo install -m 755 gopher-linux-amd64 /usr/local/bin/gopher
sudo install -m 644 packaging/systemd/gopher.service packaging/systemd/gopher.socket /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now gopher.service
```

The server ends at once until `/srv/minecraft/eula.txt` says that you agree. Then start it with `sudo systemctl start gopher.service`.
The files of an existing server have to belong to the user `minecraft`.

| Task | Command |
|---|---|
| Read the console | `journalctl --unit gopher.service --follow` |
| Type a command | `echo 'whitelist add Name' \| sudo tee /run/gopher/console` |
| Stop and save | `sudo systemctl stop gopher.service` |

Options such as `-Xmx2G` for the plugins go into the line `ExecStart=`, for which `sudo systemctl edit --full gopher.service` opens an editor.

## Docker

The image takes the Linux program from the folder of the build. Put `gopher-linux-amd64` or `gopher-linux-arm64` and the [Dockerfile](docker/Dockerfile) into one folder:

```sh
docker build --tag gopher .
mkdir server
docker run -it --name gopher --user "$(id -u):$(id -g)" --volume "$PWD/server:/server" --publish 25565:25565 --stop-timeout 120 gopher
```

After you have changed `server/eula.txt`, `docker start --attach --interactive gopher` runs it again. `docker stop gopher` saves the worlds before it ends.
With `--memory`, Gopher divides that amount between the worlds and the plugins.

## Pterodactyl

Import [egg-gopher.json](pterodactyl/egg-gopher.json) in the admin area under Nests, and create a server with it. The installation downloads a release and checks its SHA-256 sum.

Users cannot change the start command of a server with another egg. An administrator has to switch the server to this one.

## Other panels

| Setting | Value |
|---|---|
| Start command | `./gopher` in the folder of the server, after `chmod +x gopher` |
| The server is ready when the console shows | `)! For help, type ` |
| Stop command | `stop` |
| Exit code | 0 after a normal stop, 70 after a crash, 1 if the server cannot start |

A start line for Paper works too: `./gopher java -Xmx4G -jar paper.jar nogui`. The memory in it is that of the plugins.
