package gopher.live.event;

import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import com.destroystokyo.paper.event.server.WhitelistToggleEvent;
import gopher.command.CommandSource;
import gopher.gen.Events;
import gopher.gen.Skip;
import gopher.gen.Vec;
import gopher.live.LiveModule;
import gopher.live.world.HostWorld;
import gopher.value.profile.Profiles;
import io.papermc.paper.event.server.WhitelistStateUpdateEvent;
import io.papermc.paper.event.server.WhitelistStateUpdateEvent.WhitelistStatus;
import io.papermc.paper.event.world.WorldDifficultyChangeEvent;
import io.papermc.paper.event.world.WorldGameRuleChangeEvent;
import io.papermc.paper.event.world.border.WorldBorderBoundsChangeEvent;
import io.papermc.paper.event.world.border.WorldBorderBoundsChangeFinishEvent;
import io.papermc.paper.event.world.border.WorldBorderCenterChangeEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.util.List;
import java.util.Locale;
import org.bukkit.Bukkit;
import org.bukkit.Difficulty;
import org.bukkit.GameRule;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.world.LootGenerateEvent;
import org.bukkit.event.world.SpawnChangeEvent;
import org.bukkit.event.world.TimeSkipEvent;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.loot.LootContext;
import org.bukkit.loot.LootTable;

/** What changes a whole world or the server. */
final class WorldEvents {
    private static final double MILLISECOND = 1e6;
    private static final Skip[] SKIPS = Skip.values();
    private static final Difficulty[] DIFFICULTIES = Difficulty.values();
    /** Newer versions have more clocks than the one of a world, whose events share a class. */
    private static final Class<?> CLOCKS = clocks();
    private static final Constructor<?> CLOCK_SKIP = CLOCKS.getConstructors()[0];
    private static final Constructor<?> TIME_SKIP = TimeSkipEvent.class.getConstructors()[0];
    private static final MethodHandle SKIPPED = method("getSkipAmount", long.class);

    private WorldEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.TickBegins>on(Events.TickBegins.NUMBER,
                e -> EventBridge.call(e, new ServerTickStartEvent((int) e.n())), ServerTickStartEvent.class);
        bridge.<Events.TickEnds>on(Events.TickEnds.NUMBER,
                e -> EventBridge.call(e, new ServerTickEndEvent((int) e.n(), e.took() / MILLISECOND, e.left())), ServerTickEndEvent.class);
        bridge.on(Events.TimeSkips.NUMBER, WorldEvents::skipped, TimeSkipEvent.class);
        bridge.<Events.SpawnMoved>on(Events.SpawnMoved.NUMBER,
                e -> EventBridge.call(e, new SpawnChangeEvent(Wire.world(e.w()), Wire.location(e.was()))), SpawnChangeEvent.class);
        bridge.on(Events.LootMade.NUMBER, WorldEvents::looted, LootGenerateEvent.class);
        bridge.<Events.WhitelistSwitch>on(Events.WhitelistSwitch.NUMBER,
                e -> EventBridge.call(e, new WhitelistToggleEvent(e.on())), WhitelistToggleEvent.class);
        bridge.<Events.WhitelistEntry>on(Events.WhitelistEntry.NUMBER,
                e -> EventBridge.call(e, new WhitelistStateUpdateEvent(Profiles.fromWire(e.who()),
                        e.added() ? WhitelistStatus.ADDED : WhitelistStatus.REMOVED)), WhitelistStateUpdateEvent.class);
        bridge.on(Events.DifficultyChange.NUMBER, WorldEvents::hardened, WorldDifficultyChangeEvent.class);
        bridge.on(Events.RuleChange.NUMBER, WorldEvents::ruled, WorldGameRuleChangeEvent.class);
        bridge.on(Events.BorderMove.NUMBER, WorldEvents::resized, WorldBorderBoundsChangeEvent.class);
        bridge.<Events.BorderRest>on(Events.BorderRest.NUMBER, e -> {
            HostWorld world = Wire.world(e.w());
            EventBridge.call(e, new WorldBorderBoundsChangeFinishEvent(world, world.getWorldBorder(), e.was(), e.now(), e.ticks()));
        }, WorldBorderBoundsChangeFinishEvent.class);
        bridge.on(Events.BorderCenter.NUMBER, WorldEvents::centred, WorldBorderCenterChangeEvent.class);
    }

    private static Class<?> clocks() {
        Class<?> above = TimeSkipEvent.class.getSuperclass();
        return above.getSimpleName().equals("ClockTimeSkipEvent") ? above : TimeSkipEvent.class;
    }

    private static MethodHandle method(String name, Class<?> result) {
        try {
            return MethodHandles.publicLookup().findVirtual(CLOCKS, name, MethodType.methodType(result))
                    .asType(MethodType.methodType(result, org.bukkit.event.Event.class));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** The parameters differ between versions, but each has its own type. */
    @SuppressWarnings({"unchecked", "rawtypes"})
    private static org.bukkit.event.Event skip(Constructor<?> constructor, Events.TimeSkips e) {
        Class<?>[] types = constructor.getParameterTypes();
        Object[] arguments = new Object[types.length];
        String reason = switch (SKIPS[e.why()]) {
            case COMMAND -> "COMMAND";
            case NIGHTSKIP -> "NIGHT_SKIP";
            case CUSTOM -> "CUSTOM";
        };
        for (int i = 0; i < types.length; i++) {
            arguments[i] = types[i] == long.class ? (Object) e.ticks()
                    : types[i].isEnum() ? Enum.valueOf((Class<? extends Enum>) types[i], reason)
                    : types[i] == org.bukkit.World.class ? Wire.world(e.w())
                    : clock(e.clock());
        }
        try {
            return (org.bukkit.event.Event) constructor.newInstance(arguments);
        } catch (ReflectiveOperationException failure) {
            throw new IllegalStateException(failure);
        }
    }

    private static Object clock(String name) {
        return Clocks.of(NamespacedKey.fromString(name));
    }

    /** Only there in versions that have clocks. */
    private static final class Clocks {
        private static Object of(NamespacedKey name) {
            return io.papermc.paper.registry.RegistryAccess.registryAccess()
                    .getRegistry(io.papermc.paper.registry.RegistryKey.WORLD_CLOCK).get(name);
        }
    }

    private static void skipped(Events.TimeSkips e) {
        org.bukkit.event.Event event = skip(e.own() ? TIME_SKIP : CLOCK_SKIP, e);
        if (!EventBridge.call(e, event)) {
            return;
        }
        try {
            long ticks = (long) SKIPPED.invokeExact(event);
            if (ticks != e.ticks()) {
                e.ticks(ticks);
            }
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
    }

    private static void looted(Events.LootMade e) {
        HostWorld world = Wire.world(e.w());
        Block block = Wire.block(e.w(), e.block());
        Entity by = Wire.entity(e.by());
        InventoryHolder holder = Wire.entity(e.holder()) instanceof InventoryHolder vehicle ? vehicle
                : block.getState(false) instanceof InventoryHolder container ? container : null;
        LootTable table = Bukkit.getLootTable(NamespacedKey.fromString(e.table()));
        LootContext context = new LootContext.Builder(block.getLocation()).lootedEntity(by).luck(e.luck())
                .killer(by instanceof HumanEntity human ? human : null).build();
        List<ItemStack> loot = Wire.items(e.items());
        LootGenerateEvent event = new LootGenerateEvent(world, by, holder, table, context, loot, false);
        if (EventBridge.call(e, event)) {
            e.items(Wire.wire(event.getLoot()));
        }
    }

    private static void hardened(Events.DifficultyChange e) {
        EventBridge.call(e, new WorldDifficultyChangeEvent(Wire.world(e.w()),
                e.api() ? null : CommandSource.of(LiveModule.senderOf(e.sender())), DIFFICULTIES[e.now()]));
    }

    private static void ruled(Events.RuleChange e) {
        GameRule<?> rule = Registry.GAME_RULE.get(NamespacedKey.fromString(e.rule().toLowerCase(Locale.ROOT)));
        if (rule == null) {
            return;
        }
        WorldGameRuleChangeEvent event = new WorldGameRuleChangeEvent(
                Wire.world(e.w()), e.api() ? null : LiveModule.senderOf(e.sender()), rule, e.v());
        if (EventBridge.call(e, event) && !event.getValue().equals(e.v())) {
            e.v(event.getValue());
        }
    }

    private static void resized(Events.BorderMove e) {
        HostWorld world = Wire.world(e.w());
        WorldBorderBoundsChangeEvent event = new WorldBorderBoundsChangeEvent(world, world.getWorldBorder(),
                e.ticks() > 0 ? WorldBorderBoundsChangeEvent.Type.STARTED_MOVE : WorldBorderBoundsChangeEvent.Type.INSTANT_MOVE,
                e.was(), e.now(), e.ticks());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getNewSize() != e.now()) {
            e.now(event.getNewSize());
        }
        if (event.getDurationTicks() != e.ticks()) {
            e.ticks(event.getDurationTicks());
        }
    }

    private static void centred(Events.BorderCenter e) {
        HostWorld world = Wire.world(e.w());
        Location now = new Location(world, e.now().x(), 0, e.now().z());
        WorldBorderCenterChangeEvent event = new WorldBorderCenterChangeEvent(
                world, world.getWorldBorder(), new Location(world, e.was().x(), 0, e.was().z()), now.clone());
        if (EventBridge.call(e, event) && !event.getNewCenter().equals(now)) {
            e.now(new Vec(event.getNewCenter().getX(), 0, event.getNewCenter().getZ()));
        }
    }
}
