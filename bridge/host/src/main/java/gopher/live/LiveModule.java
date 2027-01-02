package gopher.live;

import gopher.boot.HostContext;
import gopher.boot.HostModule;
import gopher.boot.HostSender;
import gopher.boot.HostServer;
import gopher.boot.MovedMethods;
import gopher.command.CommandHub;
import gopher.gen.Core;
import gopher.gen.EntityInfo;
import gopher.gen.Event;
import gopher.gen.Heard;
import gopher.gen.Item;
import gopher.gen.OpException;
import gopher.gen.PlayerInfo;
import gopher.gen.Pos;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import gopher.link.LiveObjects;
import gopher.link.Region;
import gopher.live.board.Boards;
import gopher.live.boss.Bars;
import gopher.live.boss.HostRaid;
import gopher.live.entity.Entities;
import gopher.live.entity.EntityKinds;
import gopher.live.entity.HostEntity;
import gopher.live.entity.HostEquipment;
import gopher.live.entity.HostPathfinder;
import gopher.live.entity.Snapshots;
import gopher.live.event.EventBridge;
import gopher.live.inventory.Inventories;
import gopher.live.inventory.MenuBuilder;
import gopher.live.map.Maps;
import gopher.live.player.HostBanList;
import gopher.live.player.HostPlayer;
import gopher.live.player.Players;
import gopher.live.progress.Advancements;
import gopher.live.recipe.Choices;
import gopher.live.schedule.Schedulers;
import gopher.live.terrain.Terrains;
import gopher.live.trade.Merchants;
import gopher.live.world.Edits;
import gopher.live.world.HostWorld;
import gopher.live.world.Worlds;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.LiveBlocks;
import gopher.nms.Internals;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.block.BlockForms;
import gopher.value.block.BlockWorld;
import gopher.value.item.Stacks;
import gopher.value.meta.EntitySnapshots;
import gopher.value.text.English;
import gopher.value.text.Texts;
import io.papermc.paper.configuration.GlobalConfiguration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.command.BlockCommandSender;
import org.bukkit.command.CommandSender;
import org.bukkit.command.RemoteConsoleCommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.world.EntitiesLoadEvent;

/** Everything that exists in the core and not here: worlds, entities, players and inventories. */
public final class LiveModule implements LiveObjects {
    private static final int CONSOLE = -2;

    private final EventBridge events = new EventBridge();
    private Live live;
    private LiveServer server;

    @Override
    public void connect(Core core, Region region) {
        live = Live.connect(core, region);
    }

    @Override
    public void install(HostContext context) {
        Synthesizer synthesizer = context.synthesizer();
        context.serverBase(LiveServer.class.getName());
        context.movedMethods(LiveUnsafe.class.getName());
        RemoteTraits.install(synthesizer);
        FeedbackTraits.install(synthesizer);
        Worlds.install(synthesizer);
        HostEquipment.install(synthesizer);
        HostPathfinder.install(synthesizer);
        Players.install(synthesizer);
        HostBanList.install(synthesizer);
        Inventories.install(synthesizer);
        context.elementTraits("menu", MenuBuilder.Traits.class.getName());
        Bars.install(context);
        HostRaid.install(context);
        Merchants.install(synthesizer);
        Boards.install(synthesizer);
        Maps.install(synthesizer);
        Advancements.install(synthesizer);
        Terrains.install(synthesizer);
        BlockWorld.install(new LiveBlocks());
        EntitySnapshots.install(new Snapshots());
        live.schedulers(new Schedulers());
    }

    /** Registries and event classes are initialised here, while no other thread can do it at the same time. */
    @Override
    public void started(HostServer server) {
        this.server = (LiveServer) server;
        Registries.initialise();
        events.start();
        prepare();
    }

    @Override
    public void begun() {
        Live.operators().load();
        nameProxies(ServerState.settings().velocity(), ServerState.settings().bungee());
        List<CommandHub.CoreCommand> commands = new ArrayList<>();
        Live.core().serverCommands().forEach(command ->
                commands.add(new CommandHub.CoreCommand(command.name(), command.about(), command.permission())));
        server.commands().addCoreCommands(commands, LiveModule::dispatch);
        MovedMethods.resolveWith(LiveModule::resolve);
        English.from(Live.core()::serverWords);
        server.commands().onTreeChange(() -> Live.players().online().forEach(Player::updateCommands));
    }

    /** Plugins read this from fields of classes that are not in the API. */
    private static void nameProxies(boolean velocity, boolean bungee) {
        GlobalConfiguration.adopt(velocity, bungee);
        try {
            Class.forName("org.spigotmc.SpigotConfig").getField("bungee").setBoolean(null, bungee);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Builds what the first event of a kind needs, because a tick would wait for it later. */
    private static void prepare() {
        EntityKinds.prepare();
        BlockStates.prepare();
        Inventories.prepare();
        BlockForms.of(1);
        Texts.toLegacy(Texts.fromBytes(Texts.toBytes(Component.translatable("container.crafting"))));
    }

    private static Component resolve(Component text, Entity as) {
        try {
            return Texts.fromBytes(Live.core().textResolve(Texts.toBytes(text), Entities.idOf(as)));
        } catch (OpException e) {
            Live.requireRefusal(e);
            return text;
        }
    }

    /** Only the core knows its commands, and it does not know the senders that plugins have made. */
    private static boolean dispatch(CommandSender sender, String line) {
        if (!FeedbackTraits.listens(sender)) {
            return Live.core().serverDispatch(idOf(sender), line);
        }
        Heard heard = Live.core().serverAsk(line);
        heard.texts().forEach(text -> sender.sendMessage(Texts.fromBytes(text)));
        return heard.ok();
    }

    private static int idOf(CommandSender sender) {
        return switch (sender) {
            case HostEntity entity -> entity.getEntityId();
            case RemoteConsoleCommandSender remote -> RemoteTraits.idOf(remote);
            case BlockCommandSender block when block instanceof HostSender -> RemoteTraits.idOf(block);
            default -> CONSOLE;
        };
    }

    public static CommandSender senderOf(int id) {
        if (id <= RemoteTraits.FIRST) {
            return RemoteTraits.of(id);
        }
        return id == CONSOLE ? Bukkit.getConsoleSender() : Live.entities().byId(id);
    }

    @Override
    public CommandSender sender(int id) {
        return senderOf(id);
    }

    @Override
    public void event(Event event) {
        if (!Live.onServerThread()) {
            events.dispatch(event);
            return;
        }
        enter();
        Live.leavers().eventBegins();
        try {
            events.dispatch(event);
        } finally {
            Live.leavers().eventEnds();
            leave();
        }
    }

    @Override
    public void settle() {
        Lent.hurry();
        Edits.flush();
    }

    @Override
    public void enter() {
        Lent.enter();
    }

    @Override
    public void leave() {
        Lent.leave();
        Edits.flush();
    }

    @Override
    public void worldAdded(WorldInfo info) {
        HostWorld world = Live.worlds().add(info);
        Internals.worldAdded(world);
        var present = existingEntities(world);
        Terrains.added(world);
        present.forEach((chunk, group) -> {
            group.removeIf(entity -> !entity.isInWorld());
            if (!group.isEmpty()) {
                Bukkit.getPluginManager().callEvent(new EntitiesLoadEvent(chunk, group));
            }
        });
    }

    /**
     * A new world has no chunks yet. A replacement JVM joins a running world whose
     * entities will not get another chunk load. Take one snapshot before WorldInit
     * handlers can add more, and use the positions in it without remote lookups.
     */
    private static Map<Chunk, List<Entity>> existingEntities(HostWorld world) {
        if (EntitiesLoadEvent.getHandlerList().getRegisteredListeners().length == 0 || world.getEntityCount() == 0) {
            return Map.of();
        }
        Map<Chunk, List<Entity>> present = new LinkedHashMap<>();
        for (EntityInfo info : Live.core().worldEntities(world.id(), null).fresh()) {
            Entity entity = Live.entities().of(info);
            if (entity != null && !(entity instanceof Player)) {
                var at = info.at();
                Chunk chunk = world.getChunkAt((int) Math.floor(at.x()) >> 4, (int) Math.floor(at.z()) >> 4);
                present.computeIfAbsent(chunk, ignored -> new ArrayList<>()).add(entity);
            }
        }
        return present;
    }

    @Override
    public void worldRemoved(int world) {
        HostWorld gone = Live.worlds().byId(world);
        Internals.worldRemoved(gone);
        if (gone != null && gone.terrain() != null) {
            gone.terrain().forget();
        }
        Live.worlds().remove(world);
    }

    @Override
    public void playerAdded(PlayerInfo info) {
        Live.players().joined(info);
    }

    @Override
    public void entityGone(int entity, Why why, EntityInfo last, double health, double maxHealth) {
        if (why == Why.WORLD && last.id() != entity) {
            Live.entities().moved(entity, last);
            return;
        }
        HostEntity known = Live.entities().known(entity);
        Live.players().gone(entity);
        Live.entities().gone(entity, why, last, health, maxHealth);
        if (known instanceof HostPlayer player) {
            Live.leavers().left(player);
        }
    }

    @Override
    public void opChanged(UUID player, boolean op) {
        Live.operators().changed(player, op);
    }

    @Override
    public String signCommand(int player, Pos block, boolean front, String line) {
        return events.signCommand(player, block, front, line);
    }

    @Override
    public boolean fits(int choice, Item item) {
        return Choices.fits(choice, Stacks.fromWire(item));
    }

    @Override
    public String generator(String key, String name, String wanted) {
        return Terrains.wanted(key, name, wanted);
    }

    @Override
    public void done(long token, boolean ok) {
        Live.pending().done(token, ok);
    }

    @Override
    public void heartbeat(long tick) {
        live.tick((int) tick);
        Live.leavers().tickBegins();
        server.clock().tick();
        events.tickBegins((int) tick);
        server.getMobGoals().tick();
        live.runLater();
        Live.schedulers().tick();
        Live.inventories().sweep();
        Live.boards().sweep();
    }

    @Override
    public void turn() {
        Live.schedulers().takeTurns();
    }

    @Override
    public void stopped() {
        Live.schedulers().stop();
    }
}
