package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.Err;
import gopher.gen.InvInfo;
import gopher.gen.Loc;
import gopher.gen.OpException;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.trade.Merchants;
import gopher.live.world.Worlds;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.text.Texts;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.WeakReference;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.PlayerInventory;

/**
 * One object per inventory of the core for as long as somebody holds it. What a plugin has made is given back to the
 * core when nobody does any more.
 */
public final class Inventories {
    private static final String PREFIX = "org.bukkit.craftbukkit.inventory.CraftInventory";
    private static final String API = "org.bukkit.inventory.";
    private static final String USUAL = "Inventory";
    private static final int NONE = -1;
    private static final int ROW = 9;
    private static final int MOST_ROWS = 6;
    private static final int DOUBLE_CHEST = 54;
    /** The windows of these look like those of other types. */
    private static final Set<String> SAME_AS_OTHERS = Set.of("BARREL", "ENDER_CHEST", "DROPPER", "PLAYER");
    private static final Map<String, String> INTERFACES = Map.ofEntries(
            Map.entry("FURNACE", "FurnaceInventory"), Map.entry("BLAST_FURNACE", "FurnaceInventory"),
            Map.entry("SMOKER", "FurnaceInventory"), Map.entry("WORKBENCH", "CraftingInventory"),
            Map.entry("CRAFTING", "CraftingInventory"), Map.entry("ENCHANTING", "EnchantingInventory"),
            Map.entry("BREWING", "BrewerInventory"), Map.entry("MERCHANT", "MerchantInventory"),
            Map.entry("ANVIL", "AnvilInventory"), Map.entry("SMITHING", "SmithingInventory"),
            Map.entry("SMITHING_NEW", "SmithingInventory"), Map.entry("BEACON", "BeaconInventory"),
            Map.entry("LECTERN", "LecternInventory"), Map.entry("LOOM", "LoomInventory"),
            Map.entry("CARTOGRAPHY", "CartographyInventory"), Map.entry("GRINDSTONE", "GrindstoneInventory"),
            Map.entry("STONECUTTER", "StonecutterInventory"), Map.entry("JUKEBOX", "JukeboxInventory"),
            Map.entry("CHISELED_BOOKSHELF", "ChiseledBookshelfInventory"), Map.entry("SHELF", "ShelfInventory"),
            Map.entry("DECORATED_POT", "DecoratedPotInventory"), Map.entry("CRAFTER", "CrafterInventory"));

    /** What the API promises for animals that carry a saddle, armor or a chest. The older versions know only some of them. */
    private static final List<String> OF_ANIMALS = List.of("AbstractHorseInventory", "ArmoredHorseInventory", "HorseInventory",
            "SaddledHorseInventory", "LlamaInventory", "MountInventory", "SaddledMountInventory", "ArmoredMountInventory", "ArmoredSaddledMountInventory");

    private static final class Handle extends WeakReference<HostInventory> {
        private final int id;
        private final boolean ours;

        Handle(HostInventory inventory, boolean ours, ReferenceQueue<HostInventory> queue) {
            super(inventory, queue);
            id = inventory.id();
            this.ours = ours;
        }
    }

    private static final Map<String, Class<?>> CLASSES = new ConcurrentHashMap<>();

    private final Map<Integer, Handle> known = new ConcurrentHashMap<>();
    private final ReferenceQueue<HostInventory> collected = new ReferenceQueue<>();

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(HostPlayerInventory.CLASS).extending(HostPlayerInventory.class.getName()));
        NamedContainer.install(synthesizer);
        register(synthesizer, HostInventory.class, USUAL);
        Stream.of(INTERFACES.values(), OF_ANIMALS, List.of("DoubleChestInventory")).flatMap(Collection::stream).distinct()
                .filter(api -> synthesizer.exists(API + api)).forEach(api -> register(synthesizer, HostInventory.class, api));
        HalfInventory.install(synthesizer);
        HostView.install(synthesizer);
    }

    public static void prepare() {
        classFor(InventoryType.CHEST);
        classFor(InventoryType.CRAFTING);
        HostView.prepare();
    }

    public static Class<?> classFor(InventoryType type) {
        return classFor(HostInventory.class, type);
    }

    static Class<?> classFor(Class<?> base, InventoryType type) {
        return implementation(base, INTERFACES.getOrDefault(type.name(), "Inventory"));
    }

    private static Class<?> implementation(Class<?> base, String api) {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        if (base == HostInventory.class) {
            String name = nameOf(base, synthesizer.exists(API + api) ? api : USUAL);
            return CLASSES.computeIfAbsent(name, synthesizer::load);
        }
        return CLASSES.computeIfAbsent(nameOf(base, api), ignored -> synthesizer.load(register(synthesizer, base, api)));
    }

    private static String nameOf(Class<?> base, String api) {
        return PREFIX + (base == HostInventory.class ? "" : "Local") + api.replace("Inventory", "");
    }

    /** All that show an inventory of the core extend the usual one, which plugins may extend as well. */
    private static String register(Synthesizer synthesizer, Class<?> base, String api) {
        boolean core = base == HostInventory.class;
        ClassSpec spec = ClassSpec.named(nameOf(base, api)).extending(core && !api.equals(USUAL) ? PREFIX : base.getName())
                .implementing(API + (synthesizer.exists(API + api) ? api : USUAL)).traits(traits(api))
                .genericBody(SlotNames.class.getName());
        return synthesizer.register(core && api.equals(USUAL) ? spec.field("inventory", Object.class.getName()).open() : spec);
    }

    private static String[] traits(String api) {
        return switch (api) {
            case "CraftingInventory" -> new String[] {SlotNames.Crafting.class.getName()};
            case "FurnaceInventory" -> new String[] {SlotNames.Furnaces.class.getName()};
            case "SmithingInventory" -> new String[] {SlotNames.Smithing.class.getName()};
            case "DoubleChestInventory" -> new String[] {SlotNames.DoubleChests.class.getName()};
            case "AnvilInventory" -> new String[] {AnvilTraits.OfInventory.class.getName(), AnvilTraits.class.getName()};
            case "MerchantInventory" -> new String[] {Merchants.Window.class.getName()};
            default -> new String[0];
        };
    }

    public HostInventory byId(int id) {
        if (id == NONE) {
            return null;
        }
        Handle handle = known.get(id);
        HostInventory inventory = handle == null ? null : handle.get();
        if (inventory != null) {
            return inventory;
        }
        InvInfo info = Live.core().invInfo(id);
        return enter(id, info, null, null);
    }

    private HostInventory enter(int id, InvInfo info, InventoryHolder holder, Component title) {
        InventoryType type = Enums.named(InventoryType.class, info.kind(), InventoryType.CHEST);
        String api = INTERFACES.getOrDefault(type.name(), "Inventory");
        if (type == InventoryType.CHEST && info.at() != null && info.size() == DOUBLE_CHEST) {
            api = "DoubleChestInventory";
        } else if (info.holder() >= 0 && Live.entities().byId(info.holder()) instanceof Entity carrier) {
            api = promisedBy(carrier.getType(), api);
        }
        HostInventory inventory = HostContext.current().synthesizer().instantiate(
                implementation(HostInventory.class, api), type == InventoryType.ANVIL ? new AnvilTraits.Costs() : null);
        inventory.describe(id, info, type, holder, title);
        Handle fresh = new Handle(inventory, holder != null || title != null, collected);
        while (true) {
            Handle earlier = known.putIfAbsent(id, fresh);
            if (earlier == null) {
                return inventory;
            }
            HostInventory other = earlier.get();
            if (other != null) {
                return other;
            }
            known.remove(id, earlier);
        }
    }

    /** Some animals say in the API which kind of inventory they have. */
    private static String promisedBy(EntityType type, String usual) {
        if (type.getEntityClass() == null || !InventoryHolder.class.isAssignableFrom(type.getEntityClass())
                || type == EntityType.PLAYER) {
            return usual;
        }
        try {
            Class<?> promised = type.getEntityClass().getMethod("getInventory").getReturnType();
            return promised == Inventory.class ? usual : promised.getSimpleName();
        } catch (NoSuchMethodException e) {
            throw new IllegalStateException(e);
        }
    }

    /** What an entity carries: 0 for its own things, 1 for the ender chest of a player. */
    public HostInventory of(Entity entity, int which) {
        return byId(Live.core().entityInventory(Entities.idOf(entity), which));
    }

    /** An inventory whose items are somewhere else than in the core. */
    public static Inventory around(SlotSource source) {
        HostInventory inventory = HostContext.current().synthesizer().instantiate(classFor(source.type()), null);
        inventory.describe(source);
        return inventory;
    }

    /** The inventory of a block, or null. A double chest is one inventory unless only this half is wanted. */
    public HostInventory of(Block block, boolean whole) {
        return byId(Live.core().blockInventory(
                Worlds.idOf(block.getWorld()), block.getX(), block.getY(), block.getZ(), whole));
    }

    public Inventory create(InventoryHolder holder, int size, Component title) {
        if (size <= 0 || size % ROW != 0 || size > ROW * MOST_ROWS) {
            throw new IllegalArgumentException(
                    "an inventory has one to six rows of nine slots, not " + size + " slots");
        }
        return create(holder, InventoryType.CHEST, size, menuOf(size / ROW), title);
    }

    /** An inventory for the window of a menu. */
    Inventory create(MenuType menu, Component title) {
        for (InventoryType type : InventoryType.values()) {
            if (type != InventoryType.CHEST && !SAME_AS_OTHERS.contains(type.name())
                    && (type.getMenuType() == menu || type.name().equalsIgnoreCase(menu.getKey().getKey()))) {
                return create(null, type, type.getDefaultSize(), menu, title);
            }
        }
        for (int rows = 1; rows <= MOST_ROWS; rows++) {
            if (menuOf(rows) == menu) {
                return create(null, InventoryType.CHEST, rows * ROW, menu, title);
            }
        }
        throw new IllegalArgumentException("nobody can make a window of the type " + menu.getKey());
    }

    /** A window that the core has made for a plugin, and forgets when the plugin lets go of it. */
    HostInventory made(int id, Component title) {
        return enter(id, Live.core().invInfo(id), null, title);
    }

    private static MenuType menuOf(int rows) {
        return switch (rows) {
            case 1 -> MenuType.GENERIC_9X1;
            case 2 -> MenuType.GENERIC_9X2;
            case 3 -> MenuType.GENERIC_9X3;
            case 4 -> MenuType.GENERIC_9X4;
            case 5 -> MenuType.GENERIC_9X5;
            default -> MenuType.GENERIC_9X6;
        };
    }

    public Inventory create(InventoryHolder holder, InventoryType type, Component title) {
        MenuType menu = type.getMenuType();
        if (!type.isCreatable() || menu == null) {
            throw new IllegalArgumentException("nobody can make an inventory of the type " + type);
        }
        return create(holder, type, type.getDefaultSize(), menu, title);
    }

    private HostInventory create(InventoryHolder holder, InventoryType type, int size, MenuType menu, Component title) {
        Component shown = title == null ? type.defaultTitle() : title;
        int number = type == InventoryType.PLAYER ? NONE : Registries.MENUS.of(menu);
        byte[] text = Texts.toBytes(shown);
        int id = Live.core().invCreate(size, number, text);
        return enter(id, new InvInfo(type.name(), size, number, text, null, NONE), holder, shown);
    }

    /** Finds the inventory of a block again under its new number. Answers whether there still is one. */
    boolean renumber(HostInventory inventory) {
        Loc at = inventory.at();
        int fresh = Live.core().blockInventory(at.w(), (int) at.x(), (int) at.y(), (int) at.z(),
                inventory.getSize() == DOUBLE_CHEST);
        if (fresh == NONE || Live.core().invInfo(fresh).size() != inventory.getSize()) {
            return false;
        }
        known.remove(inventory.id());
        inventory.id(fresh);
        known.putIfAbsent(fresh, new Handle(inventory, false, collected));
        return true;
    }

    /** The number of an inventory, NONE for none, or another number for one that a plugin has written itself. */
    public int numberOf(Inventory inventory, int other) {
        if (inventory == null) {
            return NONE;
        }
        return inventory instanceof HostInventory own && own.source() == null ? own.id() : other;
    }

    /**
     * Opens a window unless somebody refuses, or the player is dead. An inventory that a plugin has written itself is
     * copied, because the core cannot ask it.
     */
    public boolean open(HumanEntity player, Inventory inventory) {
        HostInventory shown = switch (inventory) {
            case HostInventory own when own.source() == null -> own;
            case PlayerInventory other -> of(other.getHolder(), 0);
            case HalfInventory half -> of(half.getLocation().getBlock(), false);
            case LocalInventory local -> local.window(own -> (HostInventory) create(own.getHolder(), own.getSize(), null));
            default -> {
                HostInventory copy = (HostInventory) create(inventory.getHolder(), inventory.getSize(), null);
                copy.setContents(inventory.getContents());
                yield copy;
            }
        };
        if (shown == null) { // the block is gone
            return false;
        }
        try {
            return Live.core().viewOpen(player.getEntityId(), shown.id(), shown.titleForWindow(player)) != NONE;
        } catch (OpException e) {
            if (e.code == Err.STATE || e.code == Err.GONE) {
                return false;
            }
            throw e;
        }
    }

    /** Gives inventories back that no plugin holds any more. */
    public void sweep() {
        for (Object handle = collected.poll(); handle != null; handle = collected.poll()) {
            Handle gone = (Handle) handle;
            if (known.remove(gone.id, gone) && gone.ours) {
                Live.core().invFree(gone.id);
            }
        }
    }

    public int count() {
        return known.size();
    }
}
