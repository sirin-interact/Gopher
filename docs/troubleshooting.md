# Troubleshooting

Look into `logs/latest.log` first. Most problems are named there, near the start or at the time when something went wrong.

| What you see | What it means |
|---|---|
| `You need to agree to the EULA` | Set `eula=true` in `eula.txt` if you agree, and start again. |
| Players cannot join: not whitelisted | Since Minecraft 26.3 the whitelist is on by default. `whitelist add <name>`, or `white-list=false` in `server.properties`. |
| Outdated client or server | Players need the Minecraft version that the console names at the start. ViaVersion lets others in. |
| `Java 25 or newer is needed` | Gopher found no Java and could not download one. The lines below say why. Install Java 25 or name it with `--java`. |
| `the world was saved by Minecraft ... which is newer` | Worlds cannot go back to an older version. Start without `--minecraft`, or restore a backup. |
| `the world is in use by another process` | Paper or another Gopher still runs in this folder. |
| `there are links to other places in the world` | See [links in worlds](files.md#links-in-worlds). |
| `asks for a ... plugin heap, but this server may only use ...` | `-Xmx` is too large. It is only for the plugins here, so remove it or take a smaller one. |
| `These changed settings have no effect` | See [settings](settings.md#settings-that-differ-from-paper). |
| `[missing] ...` | A plugin has called something that Gopher does not have. If the plugin works, ignore it. If not, put the line into your report. |
| `listens to events that this server does not have yet` | The part of the plugin that waits for them does nothing. |
| `... has held up the server 3 times in ...` | A plugin takes longer than a whole tick again and again, often because it reads or writes files or a database while everybody waits. The end of the line says when. Look for a setting or an update of the plugin. |
| `... has not returned for 10 seconds` | A plugin hangs. The line names it. After 60 seconds Gopher ends the plugins and starts them again. |
| `The memory for chunks is nearly full` | New chunks wait until others are no longer needed. Lower `view-distance`, or give the server more memory, see [memory](getting-started.md#memory). |
| `Low disk space! Might not be able to save the world.` | Since Minecraft 26.1, when a save finds less than 64 MiB free where the world is. Make room soon. |
| `The plugin host is gone` | The Java process of the plugins has ended, often from a lack of memory. Gopher saves, starts it again and lets the players back in. |
| `Wrote a crash report to ...` | An error in Gopher. The worlds were saved. Please report it with the file. |

## The server is slow

A tick may take 50 ms. `/mspt` shows how long the last ones took, and `/tps` whether there were 20 in each second. If not, `/gopher report` measures ten seconds and shows what the ticks were made of:

```
Ticks in 10 seconds: 20.0 per second, on average 7.11 ms, the longest 8.29 ms
Time of a tick, and of the longest one:
  6.72 ms, 7.95 ms: plugins
  0.11 ms, 0.09 ms: spawning
  0.08 ms, 0.06 ms: random ticks
  0.20 ms, 0.19 ms: everything else
Plugins, each tick:
  6.10 ms: Shop, task ShopTask 98%
Places where entities and random ticks take the most time, on all processors together:
  0.09 ms: world, blocks 0 0 to 63 63, entities: 8 (6 slime, 1 player, 1 zombie)
Loaded now:
  world: 169 chunks, entities: 61 (59 slime, 1 player, 1 zombie), block entities: 1 (1 chest)
Machine:
  0.2 of 16 threads busy with the server, 0.2 of them with plugins
  163 of 2048 MiB of memory for worlds and players
  46 of 1024 MiB of memory for plugins
```

| What is at the top | What helps |
|---|---|
| `plugins` | The lines below name the plugin and what it does: an event, a command or a task |
| `entities`, `spawning` | Fewer entities in the places that are listed, lower `spawn-limits`, or a lower `simulation-distance` |
| `block entities`, `block ticks`, `fluid ticks`, `block events` | Fewer hoppers, farms and redstone |
| `random ticks` | A lower `simulation-distance` |
| `light`, `chunks` | Lower rates in `chunk-loading-basic`, or players who explore less at once |
| Memory near its limit | More memory, see [memory](getting-started.md#memory) |

If only some ticks are long, look at the second number, which is about the longest one. `/paper syncloadinfo` shows for which plugin the server had to wait until a chunk was loaded. A longer measurement such as `/gopher report 60` catches what happens rarely. While nobody asks, nothing of this is measured. Only a plugin that holds up the server for a whole tick three times within ten minutes is named in the log by itself.

**spark** works as a plugin. Its ticks per second, tick durations, processor and memory are those of the whole server. Its profiles show only plugins, because the rest of the server is not Java. For that there is `/gopher profile`, which writes a file for the developers of Gopher. [Speedscope](https://www.speedscope.app) and `go tool pprof` open it.

## Is it a plugin?

`/gopher report` and `/gopher plugins` show how much time each plugin takes. `gopher --no-plugins` starts without any, on a copy of the server, as protections are off then as well.

`/plugins` shows, for operators, what may not work in a plugin. `.gopher/report.txt` has the same for the plugins of a server that you have moved.

## Reporting a problem

Open an [issue](https://github.com/sirin-interact/Gopher/issues/new/choose) with the version from `/version`, the names and versions of the plugins, what you did, and `logs/latest.log`. Remove addresses and names that nobody should see.
