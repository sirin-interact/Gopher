package gopher.live.world.state;

import gopher.boot.HostContext;
import gopher.boot.pack.PackTables;
import gopher.gen.BlockView;
import gopher.live.Live;
import gopher.live.loot.LootTraits;
import gopher.live.world.HostWorld;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.meta.Metas;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;

/** Makes copies of blocks. The interface of a copy follows from the block entity that belongs to the block. */
public final class BlockStates {
    private static final String PREFIX = "org.bukkit.craftbukkit.block.Craft";
    private static final String API = "org.bukkit.block.";
    private static final String PLAIN = "BlockState";
    /** Where the API calls a block entity something else than the game does. */
    private static final Map<String, String> RENAMED = Map.of("mob_spawner", "CreatureSpawner",
            "trapped_chest", "Chest", "structure_block", "Structure", "piston", "io.papermc.paper.block.MovingPiston");
    private static final Map<String, Class<?>> TRAITS = new LinkedHashMap<>();
    /** The same for what is asked for less often. These win. */
    private static final Map<String, Class<?>> RARE = Map.ofEntries(
            Map.entry("org.bukkit.block.Bell", RareStates.OfBell.class),
            Map.entry("org.bukkit.block.Dispenser", RareStates.OfDispensers.class),
            Map.entry("org.bukkit.block.Dropper", RareStates.OfDispensers.class),
            Map.entry("org.bukkit.block.DecoratedPot", RareStates.OfPot.class),
            Map.entry("org.bukkit.block.Beacon", RareStates.OfBeacon.class),
            Map.entry("org.bukkit.block.Conduit", ConduitTraits.class),
            Map.entry("org.bukkit.block.Furnace", RareStates.OfFurnace.class),
            Map.entry("org.bukkit.block.CreakingHeart", HeartTraits.class),
            Map.entry("org.bukkit.block.BrewingStand", RareStates.OfStand.class),
            Map.entry("org.bukkit.block.Campfire", RareStates.OfCampfire.class),
            Map.entry("org.bukkit.block.SculkSensor", SculkTraits.OfSensor.class),
            Map.entry("org.bukkit.block.SculkShrieker", SculkTraits.OfShrieker.class),
            Map.entry("org.bukkit.block.SculkCatalyst", SculkTraits.OfCatalyst.class),
            Map.entry("org.bukkit.block.Jukebox", RareStates.OfJukebox.class),
            Map.entry("org.bukkit.block.Beehive", RareStates.OfHive.class),
            Map.entry("org.bukkit.block.TrialSpawner", RareStates.OfTrials.class),
            Map.entry("org.bukkit.block.Vault", RareStates.OfVault.class),
            Map.entry("io.papermc.paper.block.MovingPiston", PistonTraits.class));
    private static final Map<String, Supplier<HostBlockState>> FACTORIES = new ConcurrentHashMap<>();

    static {
        TRAITS.put("org.bukkit.block.Lectern", StationTraits.OfLectern.class);
        TRAITS.put("org.bukkit.loot.Lootable", LootTraits.Hidden.class);
        TRAITS.put("com.destroystokyo.paper.loottable.LootableInventory", LootTraits.Refilled.class);
        TRAITS.put("org.bukkit.block.Beacon", StationTraits.OfBeacon.class);
        TRAITS.put("org.bukkit.block.Beehive", StationTraits.OfHive.class);
        TRAITS.put("org.bukkit.block.DecoratedPot", StationTraits.OfPot.class);
        TRAITS.put("org.bukkit.block.Crafter", StationTraits.OfCrafter.class);
        TRAITS.put("org.bukkit.block.ChiseledBookshelf", StationTraits.OfBookshelf.class);
        TRAITS.put("org.bukkit.block.CommandBlock", StationTraits.OfCommands.class);
        TRAITS.put("org.bukkit.block.Structure", StationTraits.OfStructure.class);
        TRAITS.put("org.bukkit.block.TrialSpawner", StationTraits.OfTrial.class);
        TRAITS.put("org.bukkit.block.Sign", TileTraits.OfSign.class);
        TRAITS.put("org.bukkit.block.Skull", TileTraits.OfSkull.class);
        TRAITS.put("org.bukkit.block.Banner", TileTraits.OfBanner.class);
        TRAITS.put("org.bukkit.block.Bed", TileTraits.Colored.class);
        TRAITS.put("org.bukkit.block.ShulkerBox", TileTraits.Colored.class);
        TRAITS.put("org.bukkit.block.Chest", ContainerTraits.OfChest.class);
        TRAITS.put("org.bukkit.block.EnderChest", ContainerTraits.OfEnderChest.class);
        TRAITS.put("org.bukkit.block.Jukebox", ContainerTraits.OfJukebox.class);
        TRAITS.put("org.bukkit.block.Campfire", ContainerTraits.OfCampfire.class);
        TRAITS.put("org.bukkit.block.Dispenser", ContainerTraits.OfDispenser.class);
        TRAITS.put("org.bukkit.block.Lidded", ContainerTraits.Lid.class);
        TRAITS.put("org.bukkit.block.Lockable", ContainerTraits.Lock.class);
        TRAITS.put("org.bukkit.spawner.BaseSpawner", SpawnerTraits.class);
        TRAITS.put("org.bukkit.block.EndGateway", TileTraits.OfGateway.class);
        TRAITS.put("org.bukkit.inventory.BlockInventoryHolder", ContainerTraits.class);
        TRAITS.put("org.bukkit.Nameable", TileTraits.Named.class);
    }

    private static final String OF_GAME = "minecraft:";

    /** The full name of the block entity for each block that has one. */
    private static final class Entities {
        private static final Map<String, String> BY_BLOCK = read();

        private static Map<String, String> read() {
            Map<String, String> types = new HashMap<>();
            PackTables.Table table = HostContext.current().pack().tables().table("block_entity_type");
            if (table.rows() > 0) {
                String[] names = table.strings("name");
                int[] blocks = table.ints("blocks");
                int[] offsets = table.offsets("blocks");
                List<String> blockNames = HostContext.current().pack().keys("block");
                for (int i = 0; i < names.length; i++) {
                    for (int j = offsets[i]; j < offsets[i + 1]; j++) {
                        types.put(blockNames.get(blocks[j]), OF_GAME + names[i]);
                    }
                }
            }
            return types;
        }
    }

    /** Builders of heads look for the class and its field by their names on a real server. */
    private static final String HEAD = "Skull";
    private static final String OFFICIAL_HEAD = "org.bukkit.craftbukkit.block.CraftSkull";

    private BlockStates() {}

    /** What {@link #hasEntity} knows of each state: 0 for nothing yet, 1 and 2 for no and yes. */
    private static byte[] kept = {};

    /** Whether a block in a state has more inside than the state tells. Server thread only. */
    public static boolean hasEntity(int state) {
        if (state >= kept.length) {
            kept = new byte[Values.current().blocks().states().count()];
        }
        if (kept[state] == 0) {
            kept[state] = (byte) (entityOf(BlockForms.of(state)) == null ? 1 : 2);
        }
        return kept[state] == 2;
    }

    /** The interface of the API for a type of block entity. */
    private static String interfaceFor(String entity) {
        if (entity == null) {
            return PLAIN;
        }
        String plain = entity.substring(OF_GAME.length());
        String known = RENAMED.get(plain);
        if (known == null) {
            StringBuilder name = new StringBuilder();
            for (String word : plain.split("_")) {
                name.append(Character.toUpperCase(word.charAt(0))).append(word.substring(1));
            }
            known = name.toString();
        }
        return HostContext.current().synthesizer().exists(api(known)) ? known : "TileState";
    }

    /** A few interfaces are in another package than most. */
    private static String api(String kind) {
        return kind.indexOf('.') < 0 ? API + kind : kind;
    }

    public static void prepare() {
        if (Metas.hasInternals()) {
            register(HostContext.current().synthesizer(), HEAD);
        }
        FACTORIES.computeIfAbsent("", BlockStates::factory);
    }

    /** The name of the block entity that belongs to the block, or null. */
    public static String entityOf(BlockData block) {
        return Entities.BY_BLOCK.get(Values.current().blocks().ofState(BlockForms.stateOf(block)).name());
    }

    public static BlockState of(Block block, boolean snapshot) {
        HostWorld world = (HostWorld) block.getWorld();
        BlockData seen = BlockForms.of(world.stateAt(block.getX(), block.getY(), block.getZ()));
        if (entityOf(seen) == null) {
            return create(block, seen, null, null, snapshot, 0);
        }
        BlockView view = Live.core().blockView(world.id(), block.getX(), block.getY(), block.getZ());
        BlockData now = BlockForms.of(view.s());
        return create(block, now, entityOf(now), view.data() == null ? null : (Compound) NbtReader.network(view.data()), snapshot, view.held());
    }

    /** What is inside of a block in the world by now, or null when the block has no such entity any more. */
    static Compound insideOf(Block block, String kind) {
        HostWorld world = (HostWorld) block.getWorld();
        BlockView view = Live.core().blockView(world.id(), block.getX(), block.getY(), block.getZ());
        if (!kind.equals(entityOf(BlockForms.of(view.s())))) {
            return null;
        }
        return view.data() == null ? Compound.EMPTY : (Compound) NbtReader.network(view.data());
    }

    /** The block in the world behind a state, without a copy in between, or null when there is another kind of block. */
    static HostBlockState inWorld(HostBlockState state) {
        return state.hasPlace() && state.getBlock().getState(false) instanceof HostBlockState now
                && Objects.equals(now.kindOfTile(), state.kindOfTile()) ? now : null;
    }

    /** What a block is going to be. */
    public static BlockState planned(Block block, BlockData data) {
        return create(block, data, null, true);
    }

    /** A block that is in no world, with what is inside of it. */
    public static BlockState loose(BlockData data, Compound tile) {
        return create(null, data, tile, true);
    }

    /** What a copy of a state has inside, or null. */
    public static Compound tileOf(BlockState state) {
        return state instanceof HostBlockState host ? host.tileToCopy() : null;
    }

    static BlockState create(Block block, BlockData data, Compound tile, boolean snapshot) {
        return create(block, data, entityOf(data), tile, snapshot, 0);
    }

    private static BlockState create(Block block, BlockData data, String entity, Compound tile, boolean snapshot, int held) {
        HostBlockState state = FACTORIES.computeIfAbsent(entity == null ? "" : entity, BlockStates::factory).get();
        state.fill(block, data, entity, tile == null && entity != null ? Compound.EMPTY : tile, snapshot, held);
        if (state.getClass().getName().equals(OFFICIAL_HEAD) && Metas.hasInternals()) { // otherwise the class lacks the field
            state.twin(inside -> TileTraits.OfSkull.withField(state, inside));
        }
        return state;
    }

    private static Supplier<HostBlockState> factory(String entity) {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        String kind = interfaceFor(entity.isEmpty() ? null : entity);
        return synthesizer.factory(synthesizer.load(register(synthesizer, kind)));
    }

    static String register(Synthesizer synthesizer, String kind) {
        // Plugins know CraftBlockState as the parent of all others.
        boolean isOfficial = kind.equals(HEAD) && Metas.hasInternals();
        String className = isOfficial ? OFFICIAL_HEAD : PREFIX + (kind.equals(PLAIN) ? "PlainState" : kind.substring(kind.lastIndexOf('.') + 1));
        ClassSpec spec = ClassSpec.named(className)
                .extending((kind.equals(PLAIN) ? HostBlockState.class : HostTileState.class).getName());
        if (!kind.equals(PLAIN)) {
            Class<?> api = synthesizer.load(api(kind));
            List<String> traits = new ArrayList<>();
            for (Map<String, Class<?>> known : List.of(RARE, TRAITS)) {
                known.forEach((name, trait) -> {
                    if (synthesizer.exists(name) && synthesizer.load(name).isAssignableFrom(api)) {
                        traits.add(trait.getName());
                    }
                });
            }
            spec.implementing(api(kind)).traits(traits.toArray(String[]::new))
                    .genericBody(TileProperties.class.getName());
        }
        return synthesizer.register(isOfficial ? spec.field(TileTraits.OfSkull.FIELD, Metas.PROFILE) : spec);
    }

    /** The registered classes for every kind of block entity, for a look at what they miss. */
    public static List<Class<?>> classes() {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        return Entities.BY_BLOCK.values().stream().map(BlockStates::interfaceFor).distinct().sorted()
                .<Class<?>>map(kind -> synthesizer.load(register(synthesizer, kind))).toList();
    }
}
