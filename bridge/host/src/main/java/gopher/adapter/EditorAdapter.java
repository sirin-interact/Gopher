package gopher.adapter;

import gopher.gen.BlockView;
import gopher.live.Live;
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
    private static Supplier<? extends EditorAccess> accesses;
    private static Supplier<? extends EditorMaterial> materials;

    static void parts(Supplier<? extends EditorAccess> access, Supplier<? extends EditorMaterial> material) {
        accesses = access;
        materials = material;
    }

    private static String translation(String material) {
        Material type = Material.matchMaterial(material);
        return type == null ? material : type.translationKey();
    }

    /** Biomes are the only registry that such a plugin leaves to its adapter and that we have. */
    public void initializeRegistries() {
        Registry.BIOME.forEach(biome -> {
            String id = biome.getKey().toString();
            if (Editor.biome(id) == null) {
                Editor.addBiome(id);
            }
        });
    }

    // ---- blocks ----

    public OptionalInt getInternalBlockStateId(BlockData block) {
        return OptionalInt.of(BlockForms.stateOf(block));
    }

    public OptionalInt getInternalBlockStateId(Object state) {
        return OptionalInt.of(Editor.parsedId(state));
    }

    public Map<String, ?> getProperties(Object blockType) {
        return Values.current().blocks().byName(Editor.blockId(blockType)).propertiesBy(Editor::property);
    }

    public Object getBlockMaterial(Object blockType) {
        return materials.get().of(Material.matchMaterial(Editor.blockId(blockType)));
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
        int state = world.stateAt(x, y, z);
        if (!Editor.hasData(state)) {
            return Editor.block(state, null);
        }
        BlockView view = Live.core().blockView(world.id(), x, y, z);
        Compound.Builder data = Compound.builder();
        if (view.data() != null) {
            data.putAll((Compound) NbtReader.network(view.data()));
        }
        return Editor.block(state, data.put("id", BlockStates.entityOf(BlockForms.of(state)))
                .put("x", x).put("y", y).put("z", z).build());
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

    // ---- what there is nothing for ----

    /** Data of other versions stays as it is. */
    public Object getDataFixer() {
        return null;
    }

    /** Only an invisible structure block is ever shown this way, to draw a selection. */
    public void sendFakeNBT(Player player, Object at, Object tag) {}

    public void sendFakeOP(Player player) {}
}
