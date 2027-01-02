# Hosting

Read [getting started](getting-started.md) first. It has the download and the first start.

- [Linux with systemd](#linux-with-systemd)
- [Windows without a window](#windows-without-a-window)
- [Docker](#docker)
- [Pterodactyl](#pterodactyl)
- [Other panels](#other-panels)
- [Programs that manage the server](#programs-that-manage-the-server)
- [Restarts](#restarts)

## Linux with systemd

The [unit](../packaging/systemd) runs the server in `/srv/minecraft` as the user `minecraft`. In the folder with the program:

```sh
for file in gopher.service gopher.socket; do curl -fLO https://raw.githubusercontent.com/sirin-interact/Gopher/main/packaging/systemd/$file; done
sudo useradd --system --user-group --home-dir /srv/minecraft minecraft
sudo install -d -o minecraft -g minecraft /srv/minecraft
sudo install -m 755 gopher-linux-amd64 /usr/local/bin/gopher
sudo install -m 644 gopher.service gopher.socket /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now gopher.service
```

The server ends at once until `/srv/minecraft/eula.txt` says that you agree. Then start it with `sudo systemctl start gopher.service`.

To move an existing server there, stop it, copy its files to `/srv/minecraft` and give them to the user with `sudo chown -R minecraft:minecraft /srv/minecraft`. For another folder change `WorkingDirectory=` and `ReadWritePaths=` in the unit, and set `ProtectHome=false` if it is below `/home`.

| Task | Command |
|---|---|
| Read the console | `journalctl --unit gopher.service --follow` |
| Type a command | `echo 'whitelist add Name' \| sudo tee /run/gopher/console` |
| Stop and save | `sudo systemctl stop gopher.service` |

Options such as `-Xmx2G` for the plugins go into the line `ExecStart=`, for which `sudo systemctl edit --full gopher.service` opens an editor.

## Windows without a window

[WinSW](https://github.com/winsw/winsw/releases) runs any program as a service. Put `WinSW-x64.exe` into the folder of the server, rename it to `gopher-service.exe`, and put [gopher-service.xml](../packaging/windows/gopher-service.xml) next to it. The file expects the program under the name `gopher.exe`. Start the server once by hand for the EULA, then run as administrator:

```bat
gopher-service.exe install
gopher-service.exe start
```

`gopher-service.exe stop` saves the worlds before it ends. A service has no console: read `logs/latest.log`, and type commands in the game or over RCON (`enable-rcon` in `server.properties`).

## Docker

```sh
mkdir server
docker run -it --name gopher --user "$(id -u):$(id -g)" --volume "$PWD/server:/server" --publish 25565:25565 --stop-timeout 120 ghcr.io/sirin-interact/gopher
```

The first run writes `server/eula.txt` and ends. Agree to the EULA there and run `docker start --attach --interactive gopher`. Ctrl+P, Ctrl+Q leaves the console without stopping the server, and `docker stop gopher` saves the worlds before it ends.

[compose.yaml](../packaging/docker/compose.yaml) does the same for Docker Compose.

- `--env GOPHER_MINECRAFT=1.21.11` chooses the Minecraft version.
- Options go behind the name of the image, for example `-Xmx2G` for the memory of the plugins.
- With `--memory`, Gopher divides that amount between the worlds and the plugins.
- To update, pull the image and create the container again. Everything that has to stay is in the folder `server`.

To build the image yourself, put `gopher-linux-amd64` or `gopher-linux-arm64` and the [Dockerfile](../packaging/docker/Dockerfile) into one folder and run `docker build --tag gopher .` there.

## Pterodactyl

Import [egg-gopher.json](../packaging/pterodactyl/egg-gopher.json) in the admin area under Nests, and create a server with it. The installation downloads a release and checks its SHA-256 sum.

| Variable | Meaning |
|---|---|
| Gopher version | `latest`, or a version from the releases page. Reinstall the server after a change, worlds and plugins stay. |
| Minecraft version | `auto` takes that of the world, and the newest one for a new world. |
| Options | Added to the start command, for example `-Xmx2G` for the memory of the plugins. |

Users cannot change the start command of a server with another egg. An administrator has to switch the server to this one.

## Other panels

| Setting | Value |
|---|---|
| Start command | `./gopher` in the folder of the server, after `chmod +x gopher` |
| The server is ready when the console shows | `)! For help, type ` |
| Stop command | `stop` |
| Exit code | 0 after a normal stop, 70 after a crash, 1 if the server cannot start |

A start line for Paper works too: `./gopher java -Xmx4G -jar paper.jar nogui`. The memory in it is that of the plugins.

The environment variable `GOPHER_MINECRAFT` chooses the Minecraft version where the start line cannot be changed.

## Programs that manage the server

The management protocol of Minecraft (JSON-RPC over a WebSocket) can kick, ban and list players, change settings and game rules, save and stop. RCON works as well. In `server.properties`:

```properties
management-server-enabled=true
management-server-host=localhost
management-server-port=25585
management-server-tls-keystore=keystore.p12
management-server-tls-keystore-password=the password of the file
```

At the first start the server puts a new `management-server-secret` into the file. Programs send it in the header `Authorization: Bearer <secret>`. Web pages use the subprotocol `minecraft-v1` instead, and only those in `management-server-allowed-origins` may connect.

The port opens before the worlds do, and `server/started` says that players can join. At a stop `server/saving` and `server/saved` come before the connection ends. `server/saved` is missing if the save has failed.

Without a keystore the management server stays off, because everybody on the way could read the secret. If all programs run on the same machine, `management-server-tls-enabled=false` is enough. The port must not be open to the internet then.

## Restarts

`/restart` stops the server and starts it again in the same process, console and container. With a new program in the folder it starts that one.

If the script of `watchdog.restart-script` exists (`settings.restart-script` in `spigot.yml` before Minecraft 26.4, normally `./start.sh`), Gopher ends and runs the script instead, as Paper does. A script that starts the server in a loop is not needed.
Gopher does not run a script that still starts the jar of the old server. It does not run one as a service of systemd or in a container either, because the script would end together with it there. In these cases it restarts by itself.

After a crash Gopher ends with exit code 70. systemd, WinSW, Docker and most panels start it again then. Without one of them, the script above does it, unless `restart-on-crash` is off.
