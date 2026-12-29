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
| `asks for a ... plugin heap, but this server may only use ...` | `-Xmx` is too large. It is only for the plugins here, so remove it or take a smaller one. |
| `These changed settings have no effect` | See [settings](settings.md#settings-that-differ-from-paper). |
| `[missing] ...` | A plugin has called something that Gopher does not have. If the plugin works, ignore it. If not, put the line into your report. |
| `listens to events that this server does not have yet` | The part of the plugin that waits for them does nothing. |
| `... has not returned for 10 seconds` | A plugin hangs. The line names it. After 60 seconds Gopher ends the plugins and starts them again. |
| `The plugin host is gone` | The Java process of the plugins has ended, often from a lack of memory. Gopher saves, starts it again and lets the players back in. |
| `Wrote a crash report to ...` | An error in Gopher. The worlds were saved. Please report it with the file. |

## Is it a plugin?

`/gopher plugins` shows how much time each plugin takes. `gopher --no-plugins` starts without any, on a copy of the server, as protections are off then as well.

`/plugins` shows, for operators, what may not work in a plugin. `.gopher/report.txt` has the same for the plugins of a server that you have moved.

## Reporting a problem

Open an [issue](https://github.com/sirin-interact/Gopher/issues/new/choose) with the version from `/version`, the names and versions of the plugins, what you did, and `logs/latest.log`. Remove addresses and names that nobody should see.
