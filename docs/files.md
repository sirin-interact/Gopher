# Files, backups and updates

- [The folder .gopher](#the-folder-gopher)
- [Backups](#backups)
- [Worlds of plugins](#worlds-of-plugins)
- [Links in worlds](#links-in-worlds)
- [Going back](#going-back)
- [Updates](#updates)
- [Without internet](#without-internet)

## The folder .gopher

Everything that Gopher needs for itself is in `.gopher` in the folder of the server. Worlds, settings, plugins and logs are where Paper has them.

| | | Can be deleted |
|---|---|---|
| `backups` | Worlds and settings from before the change to Gopher or to a newer Minecraft | when you do not want to go back |
| `report.txt` | What the change from another server did | yes |
| `worlds.json` | Which worlds Gopher has taken over | no |
| `helper` | Land that is only half made, until the server stops and puts it into the worlds. That of worlds with a generator from a plugin stays here | no |
| `aside` | Chunks that were saved between `save-off` and `save-on`. They are in the worlds afterwards | no |
| `account-keys.json` | Public keys of Mojang that check signed chat when there is no network | yes |
| `crash` | Reports about crashes of the server | yes |
| `profiles` | What `/gopher profile` has written | yes |
| `names` | Names of Spigot for old plugins, only if you put them there | |
| `cache` | Data of Minecraft, libraries, Java. In `start` is Minecraft's own code as Java can load it quickly, 123 to 154 MB depending on the version. Gopher makes that by itself a while after the first new land, and again after an update | yes, while the server is stopped. The next start downloads it again |
| `run` | Files of the running server | it is emptied at every start |

## Backups

Before Gopher first writes to the main world of another server, or converts it to a newer Minecraft version, it copies it to `.gopher/backups/<world>_<date>`. The first start also copies the settings and the lists of operators, players and bans to `.gopher/backups/settings`. It never deletes these copies. Apart from worlds of plugins, see below, it makes no others.

So the daily backup is your task, as with Paper. Stop the server and copy its folder, or while it runs:

1. `save-off` stops the saving of the worlds.
2. `save-all flush` writes everything, and says `Saved the game` when it is done.
3. Copy the worlds, `plugins`, and the settings.
4. `save-on` turns the saving on again.

Until `save-on` the files in `region`, `entities` and `poi` stay as they are, unless somebody uses `save-all`, a plugin saves a world, or a command or plugin has Minecraft's own code place a structure or a tree. Chunks that leave the memory meanwhile, because players walk on, go to `.gopher/aside` and come back from there. They move into the worlds with `save-on`, `save-all` or when the server stops. If the server is killed before that, the next start does it. The same counts for a world in which a plugin has turned the saving off.

Files of players are still written between `save-off` and `save-on`. So copy the folder with them first, which is `playerdata` in the world up to 1.21.11 and `players` since 26.1. Otherwise somebody could have things in the copy that are also in a chest there.

`.gopher/cache` and `.gopher/aside` do not have to be in a backup, but `.gopher/helper` and `.gopher/worlds.json` should be. A server that starts from a copy of its folder leaves out what is in `aside`, because that is newer than the worlds next to it, and says so in the log. This also happens when you move a server that was killed between `save-off` and `save-on` to another machine, so start it once more in its old place before.

Delete `.gopher/aside` when you put back only the worlds of such a server, or the chunks in it may go into them.

## Worlds of plugins

Worlds that a plugin such as Multiverse opens are left alone until the plugin opens them. Then the same happens as with the main world: a backup in `.gopher/backups`, and a conversion if the version is older.

Up to Minecraft 1.21.11 each of them has a folder next to the main world. Since 26.1 they are inside of it, in `dimensions/minecraft/<name>`, and Gopher moves them there. What it did with each of them is added to `.gopher/report.txt`.

## Links in worlds

The folder of a world may itself be a symbolic link, for example to another disk. Links inside of it are only followed when `allowed_symlinks.txt` in the folder of the server has their targets, as on Paper. Without that, a downloaded world could make the server write to files outside of it. Each line is the beginning of a path, or a pattern:

```
/mnt/disk/
[glob]/srv/worlds/*/region
[regex]/home/[a-z]+/maps/.*
```

## Going back

`.gopher/report.txt` has the steps for your server. In short:

- If the world was not converted, stop Gopher and start the old server again. Nothing has to be copied. Paper opens worlds that Gopher has saved. If Gopher was killed or has crashed, start it once more and end it with `stop` first: land that is only half made goes into the worlds then, and without it Paper changes some blocks where the explored land ends.
- If it was converted, Paper for the new Minecraft version opens it as it is. For the old version, delete the world and copy it back from `.gopher/backups`. What was built since then is lost.

The folder `.gopher` does not disturb another server. Delete it when you are done.

## Updates

At the start and then once a day Gopher asks GitHub for its newest release. When there is one, the console says so and `/version` shows it to those with the permission `gopher.command`. The question has nothing about your server in it. `update-checker.enabled: false` in `config/paper-global.yml` turns this off, and so does `--offline`.

`gopher update` downloads the newest release, checks its SHA-256 sum and puts it in the place of the program. The one before stays next to it with `.old` at the end of its name. `/restart` or a normal restart then uses the new one. `gopher update v0.1.0` installs that version, also an older one.

A new version may need new libraries. `gopher provision` in the folder of the server, as the user of the server, downloads them while the server still runs, so that the restart does not wait for them.

In the folder of a system such as `/usr/local/bin`, `gopher update` needs `sudo`. In Docker pull the new image, and in Pterodactyl reinstall the server.

Read the [notes of the release](https://github.com/sirin-interact/Gopher/releases) first. An update of Gopher does not change the Minecraft version of your world. For that, start once with `--minecraft <version>`; Gopher makes a backup before it converts the world. Chunks are converted when they are first needed, or all of them at once with `--forceUpgrade`.

## Without internet

`gopher provision` downloads everything that a server needs, without starting it. The EULA has to be accepted in `eula.txt`. `gopher provision 1.21.11 26.4.1` does that for these versions.

Copy the folder `.gopher/cache` to the other machine, if it has the same system and processor, and start with `--offline` there. If something is missing, the error names the file, its sum and where to put it.

Many plugins download libraries of their own at their first start, into `libraries` and their own folders. Start such a server once where there is internet, and copy these folders too.

Accounts of players cannot be checked without internet, so such a server needs `online-mode=false` or a proxy.
