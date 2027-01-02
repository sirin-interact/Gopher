# Settings and commands

- [Files](#files)
- [Settings that differ from Paper](#settings-that-differ-from-paper)
- [Start options](#start-options)
- [Commands and permissions](#commands-and-permissions)
- [Proxies](#proxies)

## Files

Gopher reads the files of a Paper server where they are: `server.properties`, `bukkit.yml`, `spigot.yml`, `commands.yml`, `permissions.yml`, `help.yml`, the folder `config` with `paper-global.yml` and `paper-world-defaults.yml`, and `paper-world.yml` in the folder of a world. The names and values are those of the [Paper documentation](https://docs.papermc.io/paper/reference/configuration/).

It adds missing entries to `server.properties` and creates files that a new server does not have. What you have written stays, except that `/whitelist on`, `/setidletimeout` and the like are noted in `server.properties`. Restart the server after a change of a file. `/paper reload` and `/spigot reload` read the settings again too, as far as they can change while the server runs.

`difficulty` and `hardcore` only count for new worlds. The Nether, the End and the worlds of datapacks have a difficulty of their own, as on Paper, so `/difficulty` counts for the world in which it is used. A hardcore world is always hard, and who dies comes back as a spectator. A single world that a plugin has made hardcore only says so to plugins, as on Paper.

Since Minecraft 26.4 Paper has everything of `bukkit.yml` and `spigot.yml` in its own two files. Once `paper-global.yml` is that new, Gopher ignores the old files, as Paper does.

Files of forks, such as `purpur.yml` or `pufferfish.yml`, are not read. The log says so if one is there.

## Settings that differ from Paper

Nearly all settings of `bukkit.yml`, `spigot.yml` and the files of Paper that change the game have their effect, and what differs is below. In `server.properties` three do nothing: `enable-jmx-monitoring`, because the server does not run in Java (`/mspt` and `/gopher report` show how long ticks take), and `text-filtering-config` and `text-filtering-version`, which belong to the chat filter of Realms. The log names them if you have changed them:

```
[12:00:00 WARN]: These changed settings have no effect in Gopher: enable-jmx-monitoring in server.properties
```

Settings that only tune the inside of Paper pass without a word, because Gopher is built differently. These are the ones that people ask about:

| Setting | In Gopher |
|---|---|
| Threads (`chunk-system.*`, `misc.netty-threads`, `misc.chat-threads.*`) | The number of threads follows the processor. |
| `chunk-loading-advanced.player-max-concurrent-chunk-loads`, `player-max-concurrent-chunk-generates` | No limit. The rates in `chunk-loading-basic` work. |
| `players.auto-save.max-per-tick` | No limit. Players are saved in different ticks, and the files are written while the ticks go on. `players.auto-save.rate` works. |
| `max-tick-time` in `server.properties` | `watchdog.timeout-seconds` ends a server that hangs (`settings.timeout-time` in `spigot.yml`). |
| `hopper.can-load-chunks` | Hoppers run only where the chunks around them are loaded, so they have none to load. |
| `environment.optimize-explosions` | There is only one implementation. |
| `spam-limiter.incoming-packet-threshold` | Quick clicks are never ignored. `packet-limiter` limits them. |
| `key-rotation-period-seconds` in `server.properties` | Every connection has a key of its own. |
| `entities.markers.tick`, `entities.armor-stands.do-collision-entity-lookups`, `entities.behavior.stuck-entity-poi-retry-delay`, `chunks.prevent-moving-into-unloaded-chunks`, `chunks.unload-frozen-chunks`, `maps.item-frame-map-cursor-update-interval`, `misc.max-tracking-combat-entries`, `scoreboards.track-plugin-scoreboards`, `tick-rates.behavior.*`, `tick-rates.sensor.*` | No effect, although their names sound like a change of the game. |
| `spark.*` | spark is not built in. Its plugin works, and `/gopher report` needs no plugin, see [a slow server](troubleshooting.md#the-server-is-slow). |

Other differences:

- `item-validation.book.author`, `page` and `title`, `display-name` and `lore-line`: what is too long is cut, on items that players in creative mode make up, in books that players write, and in the names of anvils. Commands and plugins may give longer texts, which stay until a player in creative mode moves the item. Values that no item can have, such as a stack of 500 or a cooldown of 0 seconds, end the connection of a player in creative mode who sends them, as in the game, and `/give` says what is wrong with them.
- `misc.redstone-implementation`: `ALTERNATE_CURRENT` and `EIGENCRAFT` are the same here. A whole net of redstone wire changes at once, and each block around it hears of that once. Machines that depend on the order of updates may behave differently.
- `entities.tracking-range-y`: a group that says `default` has no limit up and down.
- `environment.generate-flat-bedrock` counts for land that Minecraft's generator makes. What was bedrock above the lowest layer or below the roof becomes deepslate, in the nether netherrack.
- `environment.locate-structures-outside-world-border`: when the nearest structure lies outside of the border, `/locate`, maps and eyes of ender find none, also if there is one farther away inside.
- `environment.fix-missing-tree-snow` counts for new land of Minecraft's generator. Snow lies on all layers of leaves there and on the ground below them.
- `misc.below-zero-generation-in-existing-chunks`: with `false`, chunks from before Minecraft 1.18 end at the height 0 as before. Chunks that have been converted already stay as they are.
- `entities.spawning.iron-golems-can-spawn-in-air`: villagers then also call iron golems to places where the block below does not bear them, such as slabs.
- `simulation-distance` in `server.properties`: when it is smaller than `view-distance`, the official server also lets mobs appear in the land beyond it, where they stand still. Here all of them appear where the land runs.
- `misc.catchup-ticks`: `default` stands for 1, so time that is lost in a slow tick is not made up for.
- `-Xmx` is the memory of the plugins, see [memory](getting-started.md#memory).
- `update-checker.enabled` decides whether Gopher looks for its own new releases, see [updates](files.md#updates).
- `enforce-secure-profile` in `server.properties` counts only with `online-mode=true`, as in the game, so nobody behind a proxy has to sign the chat. `[Not Secure]` before a line of chat in the log says that no signature proves who has said it.
- `allowed-connection-ids`, `enable-legacy-status` and `status-contact-details` in `server.properties` work since Minecraft 26.4, as in the game. With `allowed-connection-ids=front`, players enter `front@play.example.com` as the address. For everybody else the server seems to be offline, also for clients before 26.4.
- `/reload` does not load plugins again. It would leave parts of the old ones behind, so restart the server. `/minecraft:reload` reads the datapacks again, and `/paper reload` the settings.

## Start options

`gopher --help` lists all of them. The options of Paper and the parts of its start line work, among them `--port`, `--world`, `--plugins`, `--add-plugin`, `--forceUpgrade`, `--nogui` and `--safeMode`, which leaves out the datapacks. Gopher has these in addition:

| Option | |
|---|---|
| `--minecraft <version>` | Run this Minecraft version, see [getting started](getting-started.md#minecraft-version) |
| `--no-plugins` | Start without plugins and without their Java process |
| `--no-backup` | Do not copy an existing world before the first change to it |
| `--java <path>` | Use this Java |
| `--keep-heap` | Never lower the memory for plugins that `-Xmx` sets |
| `--offline` | Never download anything, see [without internet](files.md#without-internet) |
| `--noconsole` | Do not read commands from the console |

`--server-name` and `--serverId` are accepted and do nothing. The log says so.

Two commands do not start the server: `gopher provision` prepares the data of a version, and `gopher update` installs a new release.

`GOPHER_MINECRAFT` in the environment chooses the Minecraft version when the start line does not. `PAPER_VELOCITY_SECRET` replaces `proxies.velocity.secret`, as on Paper.

If your players have their accounts somewhere else than at Mojang, name the service in the start line as for Paper: `-Dminecraft.api.session.host=https://...` with `-Dminecraft.api.services.host`, `-Dminecraft.api.discovery.host`, or `-javaagent:authlib-injector.jar=https://...`.

## Commands and permissions

The commands of Minecraft have their usual permissions, `minecraft.command.<name>`. `/perf`, `/jfr`, `/debug start` and `/debug stop` measure nothing here and name `/gopher report` and `/gopher profile` instead. These are not from Minecraft:

| Command | Permission | Without a permission plugin | |
|---|---|---|---|
| `/gopher report [seconds]` | `gopher.command` | operators from level 3 | Measures for ten seconds what a tick is made of, see [a slow server](troubleshooting.md#the-server-is-slow) |
| `/gopher plugins` | `gopher.command` | operators from level 3 | How much time each plugin has used in its event handlers since the start, slowest first |
| `/gopher profile [seconds]` | `gopher.command` | operators from level 3 | Writes which code of Gopher itself was busy to `.gopher/profiles` |
| `/plugins`, `/pl` | `bukkit.command.plugins` | everybody | Loaded plugins. With `gopher.command` also what may not work in them |
| `/version`, `/ver`, `/about` | `bukkit.command.version` | everybody | Version of the server or of a plugin |
| `/tps` | `bukkit.command.tps` | operators from level 2 | Ticks per second |
| `/mspt` | `bukkit.command.mspt` | operators from level 2 | Time that a tick takes |
| `/restart` | `bukkit.command.restart` | operators of level 4 | Stops the server and starts it again, see [restarts](hosting.md#restarts) |
| `/reload` | `bukkit.command.reload` | operators of level 4 | Without plugins it reads the datapacks and the settings again, otherwise it says why plugins are not loaded again |
| `/paper` and its parts | `bukkit.command.paper.<part>` | operators of level 4 | See below |

`/paper` has these parts. Files go to the folders `debug` and `dumps`.

| | |
|---|---|
| `reload` | Reads the settings again, like `/spigot reload` |
| `entity list [type]`, `mobcaps`, `playermobcaps` | Which entities there are, where most of them are, and how many more may spawn |
| `syncloadinfo` | For which plugin or part of the server everything had to wait until a chunk was there |
| `debug chunks` | Writes all chunks that the server deals with to a file |
| `fixlight [radius]` | Computes the light of the chunks around you again |
| `dumpplugins`, `dumplisteners [event]` | Writes what is known about the plugins and who listens to which event to a file, or shows it for one event |
| `heap` | Writes the memory of the plugins and of the server to files. The server stands still meanwhile |
| `dumpitem`, `version` | The data of the item in your hand, the version |

## Proxies

**Velocity**, with `player-info-forwarding-mode = "modern"`: set `online-mode=false` in `server.properties`, and in `config/paper-global.yml`

```yaml
proxies:
  velocity:
    enabled: true
    online-mode: true
    secret: the content of forwarding.secret
```

Gopher does not start with an empty secret, because everybody could join under any name.

**BungeeCord** and its forks, with `ip_forward: true`: set `online-mode=false`, and `proxies.bungee-cord.enabled: true` in `config/paper-global.yml`. On a server that still has `spigot.yml` it is `settings.bungeecord: true` there. This kind of forwarding can be forged, so a firewall has to keep everybody but the proxy away from the port.

`proxies.proxy-protocol: true` is for a load balancer that sends the PROXY protocol. It needs the same firewall.
