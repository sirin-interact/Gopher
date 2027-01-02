# For authors of plugins

- [What a plugin runs on](#what-a-plugin-runs-on)
- [Recognising Gopher](#recognising-gopher)
- [What is missing](#what-is-missing)
- [Server internals](#server-internals)
- [Custom blocks and items](#custom-blocks-and-items)
- [Testing](#testing)

## What a plugin runs on

Plugins run in a JVM of their own, on Java 25 or newer and with the `paper-api` of the Minecraft version. The world, the entities and the players are in another process, written in Go. Your plugin does not notice much of that:

- `plugin.yml` and `paper-plugin.yml` work, with bootstrappers, loaders and libraries.
- Events, scheduler, commands, services, permissions and configuration behave as on Paper. As there, use the world only on the server thread.
- A call into the server costs more than a method call, usually less than a microsecond. Repeated reads of blocks in a chunk section are answered inside of the JVM.
- `/reload` does not exist. If the JVM ends, for example from a lack of memory, Gopher saves, disconnects the players, starts it again and enables all plugins anew.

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

## What is missing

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
- A handler that you add to the Netty pipeline of a player sees the packets of that player and may change or drop them. As on Paper, the players are shared out among up to four network threads. A handler that takes its time, or calls the API, holds up the other players of its thread, so keep it short.
- Mixins and patches of the server have nothing to work on.

What can be done with the API works better here, and in the next version of Minecraft too.

## Custom blocks and items

A Paper bootstrapper can append entries to `BuiltInRegistries.BLOCK` and `BuiltInRegistries.ITEM` through the end of `LifecycleEvents.DATAPACK_DISCOVERY`. Append the states of each new block to `Block.BLOCK_STATE_REGISTRY` in the order of its state definition. Register the block before its block item. The [Inlay test plugin](../bridge/host/src/testPlugins/inlay/java/inlay/Bootstrap.java) shows this for a pillar with three orientations and a separate item.

Gopher checks the complete registration before opening the worlds. Names must be unique within each registry. Vanilla IDs stay in place. The state and item tables each hold at most 65,536 entries, including vanilla entries. The server and the client use the registered maximum stack size of each new item (1 to 99).

Register the same entries in the same order when replacing a plugin JVM while the game is running. A datapack reload can change tags. To add, reorder or remove entries, restart the server. Keep names and property values stable so saved blocks and items can be read even when their numeric IDs move.

If an engine is missing, its unknown blocks look like air. Gopher keeps the original palette on disk until a block changes in that 16 × 16 × 16 section. Restore the engine before editing the affected sections. Gopher recalculates heights and light for the blocks it can read and keeps unread inventory entries for a later start.

When several plugins add blocks, check how each engine identifies its own states. CraftEngine 26.12.3 treats later additions as part of its own table. Register other blocks first to prevent an out-of-range lookup when digging. Inlay sets the optional CraftEngine dependency to `load: AFTER` for bootstrap and server loading in [paper-plugin.yml](../bridge/host/src/testPlugins/inlay/resources/paper-plugin.yml).

Use the namespaced keys with `RegistryKey.BLOCK`, `RegistryKey.ITEM`, block data and commands. The server saves those keys and properties. The Bukkit `Material` enum and a vanilla client's registries stay fixed. Gopher uses the engine's block material mapping when available, otherwise stone for a solid block or structure void for one without collision. A block item uses the corresponding vanilla item when available. Other items appear as paper. The engine supplies the resource pack, detailed visuals and custom gameplay. The core uses the display state's physical traits with the registered hardness and light level. Java block subclasses do not run in the core.

The [Inlay test](../cmd/gopher/inlay_test.go) checks placement, stacks, datapack reload, saved worlds and recovery after the plugin JVM exits. To run [the ModelEngine test](../cmd/gopher/modelengine_test.go) alongside it, put your copy of ModelEngine R4.1.1 in `$GOPHER_PLUGINS/modelengine.jar`. The test checks the generated assets, summons a model, uses its hitbox and verifies that a hit damages the underlying pig. It checks the display and tracker again after a server restart and after replacing the JVM.

ModelEngine R4.1.1 expects a skin URL when generating player skins on join. The offline test sets `Model-Engine.User-Limb.Eager-Generate-Skins` to `false` in the plugin's `config.yml` because its bot has no skin URL. We also tested the default setting with a profile that supplied a local test skin.

On JVM replacement, startup plugins listening for `EntitiesLoadEvent` receive the existing entities grouped by chunk. This lets ModelEngine restore models it has saved on those entities. A new model can still be lost if the JVM dies before the plugin writes its data. With R4.1.1 we saw `modelengine:model_data` on the pig at normal shutdown, but a `save-all flush` just after summoning it left that key absent.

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
