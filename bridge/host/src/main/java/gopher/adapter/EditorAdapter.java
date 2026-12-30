package gopher.adapter;

import gopher.gen.BlockView;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Snapshots;
import gopher.live.entity.Spawner;
import gopher.live.world.HostWorld;
import gopher.live.world.state.BlockStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.util.List;
import java.util.Map;
import java.util.OptionalInt;
import java.util.Set;
import java.util.function.Supplier;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.Biome;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.inventory.BlockInventoryHolder;
import org.bukkit.inventory.ItemStack;

/** What a plugin that edits worlds asks of the inside of a server, answered by the core. Types of the plugin are Object here. */
public class EditorAdapter {
    private static final List<String> CONTENTS = List.of("Items", "item", "RecordItem", "Book", "LootTable", "LootTableSeed");
    private static final String STRUCTURE_BLOCK = "minecraft:structure_block";
    private static final int HIGHEST_OPERATOR = 28; // the number of the event that makes a client think so
    private static Supplier<? extends EditorAccess> accesses;
    private static Supplier<? extends EditorMaterial> materials;
    private static EditorFixer fixer;

    static void parts(Supplier<? extends EditorAccess> access, Supplier<? extends EditorMaterial> material, EditorFixer fixing) {
        accesses = access;
        materials = material;
        fixer = fixing;
    }

    private static String translation(String material) {
        Material type = Material.matchMaterial(material);
        return type == null ? material : type.translationKey();
    }

    /** What such a plugin leaves to its adapter. */
    public void initializeRegistries() {
        Registry.BIOME.forEach(biome -> {
            String id = biome.getKey().toString();
            if (Editor.biome(id) == null) {
                Editor.addBiome(id);
            }
        });
        EditorNature.register();
        fixer.learnNumbers();
    }

    // ---- blocks ----

    public OptionalInt getInternalBlockStateId(BlockData block) {
        return OptionalInt.of(BlockForms.stateOf(block));
    }

    public OptionalInt getInternalBlockStateId(Object state) {
        return OptionalInt.of(Editor.parsedId(state));
    }

    public Map<String, ?> getProperties(Object blockType) {
        var known = Values.current().blocks().byName(Editor.blockId(blockType));
        return known == null ? Map.of() : known.propertiesBy(Editor::property); // editors have blocks of their own
    }

    public Object getBlockMaterial(Object blockType) {
        Material type = Material.matchMaterial(Editor.blockId(blockType));
        return materials.get().of((type == null ? Material.AIR : type).createBlockData());
    }

    /** Of a type or of one of its states. */
    public Object getMaterial(Object block) {
        return Editor.isState(block) ? materials.get().of(BlockForms.of(Editor.idOf(block))) : getBlockMaterial(block);
    }

    public Object getRichBlockName(Object blockType) {
        return Editor.translated(translation(Editor.blockId(blockType)));
    }

    public Object getBlock(Location at) {
        return Editor.state(((HostWorld) at.getWorld()).stateAt(at.getBlockX(), at.getBlockY(), at.getBlockZ()));
    }

    /** With everything inside, as a file has it. */
    public Object getFullBlock(Location at) {
        HostWorld world = (HostWorld) at.getWorld();
        int x = at.getBlockX();
        int y = at.getBlockY();
        int z = at.getBlockZ();
        return Editor.block(world.stateAt(x, y, z), dataAt(world, x, y, z));
    }

    /** Null for a block without data. */
    static Compound dataAt(HostWorld world, int x, int y, int z) {
        int state = world.stateAt(x, y, z);
        if (!Editor.hasData(state)) {
            return null;
        }
        BlockView view = Live.core().blockView(world.id(), x, y, z);
        Compound.Builder data = Compound.builder();
        if (view.data() != null) {
            data.putAll((Compound) NbtReader.network(view.data()));
        }
        return data.put("id", BlockStates.entityOf(BlockForms.of(state))).put("x", x).put("y", y).put("z", z).build();
    }

    /** For editors that work on whole chunks. */
    public Object get(World world, int chunkX, int chunkZ) {
        return EditorChunk.of((HostWorld) world, chunkX, chunkZ);
    }

    /** The core lights what has changed. */
    public Object getRelighterFactory() {
        return Editor.idleLighting();
    }

    public int getInternalBiomeId(Object biome) {
        return Registries.BIOMES.of(Registry.BIOME.get(NamespacedKey.fromString(Editor.biomeId(biome))));
    }

    public Object createWorldNativeAccess(World world) {
        return accesses.get().of((HostWorld) world);
    }

    public Set<?> getSupportedSideEffects() {
        return Editor.effects("NEIGHBORS", "UPDATE", "VALIDATION");
    }

    public boolean canPlaceAt(World world, Object at, Object state) {
        int fitted = Live.core().blockFit(((HostWorld) world).id(), Editor.x(at), Editor.y(at), Editor.z(at), Editor.idOf(state));
        return !BlockForms.of(fitted).getMaterial().isAir();
    }

    public boolean clearContainerBlockContents(World world, Object at) {
        if (!Editor.hasData(((HostWorld) world).stateAt(Editor.x(at), Editor.y(at), Editor.z(at)))) {
            return false; // asked for every single block
        }
        BlockState state = world.getBlockAt(Editor.x(at), Editor.y(at), Editor.z(at)).getState();
        if (!(state instanceof BlockInventoryHolder)) {
            return false;
        }
        BlockView view = Live.core().blockView(((HostWorld) world).id(), state.getX(), state.getY(), state.getZ());
        Compound data = view.data() == null ? Compound.EMPTY : (Compound) NbtReader.network(view.data());
        for (String content : CONTENTS) {
            data = data.without(content);
        }
        Live.core().blockSetEntity(((HostWorld) world).id(), state.getX(), state.getY(), state.getZ(), NbtWriter.network(data));
        return true;
    }

    // ---- biomes ----

    public Object getBiome(Location at) {
        return Editor.biome(at.getWorld().getBiome(at.getBlockX(), at.getBlockY(), at.getBlockZ()).getKey().toString());
    }

    public void setBiome(Location at, Object biome) {
        Biome known = Registry.BIOME.get(NamespacedKey.fromString(Editor.biomeId(biome)));
        if (known != null) {
            at.getWorld().setBiome(at.getBlockX(), at.getBlockY(), at.getBlockZ(), known);
        }
    }

    @SuppressWarnings("deprecation")
    public void sendBiomeUpdates(World world, Iterable<?> chunks) {
        for (Object chunk : chunks) {
            world.refreshChunk(Editor.chunkX(chunk), Editor.chunkZ(chunk));
        }
    }

    // ---- entities ----

    public Object getEntity(Entity entity) {
        return entity instanceof Player ? null
                : Editor.entity(entity.getType().getKey().toString(), NbtReader.file(Snapshots.write(entity)));
    }

    /** The copy gets an identity of its own. */
    public Entity createEntity(Location at, Object entity) {
        EntityType type = Registry.ENTITY_TYPE.get(NamespacedKey.fromString(Editor.entityId(entity)));
        if (type == null) {
            return null;
        }
        Compound data = Editor.dataOf(entity);
        Entity made = Spawner.make(at, type, data == null ? Compound.EMPTY
                : data.without("UUID").without("Pos").without("Rotation").without("id"));
        return Spawner.add(made, SpawnReason.CUSTOM) ? made : null;
    }

    // ---- items ----

    public Object getRichItemName(Object item) {
        return Editor.translated(translation(Editor.itemId(item)));
    }

    public ItemStack adapt(Object item) {
        Compound components = Editor.dataOf(item);
        return Stacks.fromForeign(Compound.builder().put("id", Editor.itemId(item)).put("count", Editor.amount(item))
                .put("components", components == null || components.isEmpty() ? null : components).build());
    }

    public Object adapt(ItemStack stack) {
        Compound template = stack.isEmpty() ? Compound.builder().put("id", "minecraft:air").build() : Stacks.toTemplate(stack);
        Compound components = template.compound("components");
        return Editor.item(template.string("id"), components == null ? Compound.EMPTY : components, stack.getAmount());
    }

    // ---- what the code of the game makes ----

    public Object getDataFixer() {
        return fixer;
    }

    public boolean generateTree(Object type, World world, Object session, Object at) {
        return EditorNature.tree(Editor.keyOf(type), (HostWorld) world, session, at);
    }

    public boolean generateFeature(Object type, World world, Object session, Object at) {
        return EditorNature.draw(false, Editor.keyOf(type), (HostWorld) world, session, at);
    }

    public boolean generateStructure(Object type, World world, Object session, Object at) {
        return EditorNature.draw(true, Editor.keyOf(type), (HostWorld) world, session, at);
    }

    public boolean regenerate(World world, Object region, Object extent, Object options) {
        return EditorNature.regenerate((HostWorld) world, region, extent, options);
    }

    // ---- what only one player sees ----

    /** An invisible structure block, whose frame shows a selection. */
    public void sendFakeNBT(Player player, Object at, Object tag) {
        Compound data = Editor.data(tag);
        Live.core().playerFakeTile(player.getEntityId(), Editor.x(at), Editor.y(at), Editor.z(at), STRUCTURE_BLOCK, NbtWriter.network(data));
    }

    public void sendFakeNBT(Player player, Object at, Object block, Object tag) {
        sendFakeNBT(player, at, tag);
    }

    /** Clients show such frames only to operators. */
    public void sendFakeOP(Player player) {
        Live.core().playerStatus(player.getEntityId(), player.getEntityId(), HIGHEST_OPERATOR);
    }
}
