# For authors of plugins

- [What a plugin runs on](#what-a-plugin-runs-on)
- [Recognising Gopher](#recognising-gopher)
- [What the log says](#what-the-log-says)
- [Server internals](#server-internals)
- [Testing](#testing)

## What a plugin runs on

Plugins run in a JVM of their own, on Java 25 or newer and with the `paper-api` of the Minecraft version. The world, the entities and the players are in another process, written in Go. Your plugin does not notice much of that:

- `plugin.yml` and `paper-plugin.yml` work, with bootstrappers, loaders and libraries.
- Events, scheduler, commands, services, permissions and configuration behave as on Paper. As there, use the world only on the server thread.
- Blocks, biomes and light of loaded chunks are read from the memory of the server, on every thread and without a call. On Windows the first reads of a chunk section are calls. Other calls into the server cost more than a method call, usually less than a microsecond.
- Some listeners keep work from being shared among threads, so add them only if you need them: `EntityMoveEvent` for every mob that moves, `EntityExhaustionEvent` for every step of a player, `BlockPhysicsEvent` for water, lava, fire and pistons.
- `/reload` does not load plugins again, a change of a plugin needs a restart. If the JVM ends, for example from a lack of memory, Gopher saves, disconnects the players, starts it again and enables all plugins anew.

| Minecraft | `paper-api` |
|---|---|
| 26.4.1 | `26.4.1.build.91-beta` |
| 26.3 | `26.3.build.278-stable` |
| 26.2 | `26.2.build.135-stable` |
| 26.1.2 | `26.1.2.build.74-stable` |
| 1.21.11 | `1.21.11-R0.1-20261212.192922-92` |

Build against the oldest version that you support, as for Paper. Classes that were built against older versions are adapted while they load.

## Recognising Gopher

You should not need it. If you do:

```java
boolean gopher = ServerBuildInfo.buildInfo().brandId().asString().equals("gopher:gopher");
```

`ServerBuildInfo.isBrandCompatible(ServerBuildInfo.BRAND_PAPER_ID)` is true, so a plugin that asks for Paper this way gets what it wants. `Bukkit.getName()` returns `Gopher`. `Bukkit.getVersion()` and `getBukkitVersion()` have the form of Paper, with the build of `paper-api` in them.

## What the log says

When your plugin loads, the log says how it fits:

```
[12:00:00 INFO]: MyPlugin 1.0: compatible
[12:00:00 WARN]: MyPlugin 1.0: may miss something, uses 2 classes of server internals that Gopher does not have (ca.spottedleaf..., ...)
```

A method of the API that Gopher does not have yet is named at the first call from each class:

```
[12:00:00 WARN]: [missing] org.bukkit.World#getTickableTileEntityCount()I [MyPlugin at com.example.MyPlugin] -> neutral
```

| End of the line | What the call did |
|---|---|
| `neutral` | It returned zero, false, an empty text or an empty collection |
| `null` | It returned null, where the API allows that |
| `throws` | It threw an `UnsupportedOperationException`, because every answer could mislead |
| `ignored` | A setter did nothing |

Some events of the API are never called. A plugin that listens to one of them is named at the start: `MyPlugin listens to events that this server does not have yet: AsyncStructureGenerateEvent`. [silent-events.txt](../bridge/host/src/main/resources/gopher/plugin/silent-events.txt) has all of them and says why.

Please open an [issue](https://github.com/sirin-interact/Gopher/issues/new/choose) for what you miss. The line from the log and one sentence about what you use it for are enough.

## Server internals

If a jar links to `net.minecraft`, Gopher loads the classes of Mojang's server of this version, with Mojang's names, and adds what Paper adds to them. Plugins made with paperweight and its Mojang mappings work without a change of names. On 1.21.11, plugins with the names of Spigot are translated, if Paper has run in the folder before.

- Registries, items, components, packets and codecs are real.
- `getHandle()` works for the usual classes of `org.bukkit.craftbukkit`, for example `CraftPlayer`, `CraftWorld` and `CraftItemStack`.
- `MinecraftServer`, levels and entities are there, but they never tick. They hold what plugins usually read. Changing a field in them, or calling a method that would act on the world, does not reach the real one. Use the API for that.
- A handler that you add to the Netty pipeline of a player sees the packets of that player and may change or drop them. As on Paper, the players are shared out among a few network threads, here half as many as the machine has, but not more than eight. A handler that takes its time, or calls the API, holds up the other players of its thread, so keep it short. Every packet in its direction goes through the JVM because of it. Listeners of ProtocolLib cost less: only the types of packets that they name go there, and a few that the JVM always has to follow, such as clicks in windows.
- An item can have a value that Mojang's classes refuse, such as a cooldown of 0 seconds from a datapack. Through these classes plugins see such an item without that component, as on Paper. The item keeps it, also when a plugin changes something else about it, and the console names each kind of component once.
- Mixins and patches of the server have nothing to work on.

What can be done with the API works better here, and in the next version of Minecraft too.

## Testing

You need the program, an empty folder and your jar:

```sh
gopher --minecraft 1.21.11 --add-plugin build/libs/MyPlugin.jar
```

Repeat it for each version of Minecraft that you support, each in its own folder. Look for `[missing]` in `logs/latest.log`. `/gopher report` shows how much time your handlers, tasks and commands take.

Options of the JVM in the start line go to the one with the plugins, so a debugger connects as usual:

```sh
gopher -agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=127.0.0.1:5005
```

A breakpoint on the server thread looks like a plugin that hangs, and Gopher ends the JVM after 60 seconds. Set `watchdog.timeout-seconds: -1` in `config/paper-global.yml` while you debug.
