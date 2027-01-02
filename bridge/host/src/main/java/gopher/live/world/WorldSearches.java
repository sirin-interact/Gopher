package gopher.live.world;

import gopher.live.Live;
import gopher.live.event.SearchEvents;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import io.papermc.paper.event.world.StructuresLocateEvent;
import io.papermc.paper.math.Position;
import io.papermc.paper.raytracing.BlockCollisionMode;
import io.papermc.paper.raytracing.PositionedRayTraceConfigurationBuilder;
import io.papermc.paper.raytracing.RayTraceTarget;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;
import java.util.function.Predicate;
import org.bukkit.FluidCollisionMode;
import org.bukkit.Keyed;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.generator.structure.GeneratedStructure;
import org.bukkit.generator.structure.Structure;
import org.bukkit.generator.structure.StructurePiece;
import org.bukkit.generator.structure.StructureType;
import org.bukkit.inventory.ItemStack;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapView;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.util.BiomeSearchResult;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.StructureSearchResult;
import org.bukkit.util.Vector;

/** Looks for structures and biomes. */
public final class WorldSearches {
    private static final int CHUNK = 16;
    private static final int BOX = 6;
    /** Structures that have several forms, which share a tag. */
    private static final Set<String> FAMILIES = Set.of("village", "mineshaft", "ocean_ruin", "shipwreck", "ruined_portal");
    private static final Map<String, String> RENAMED = Map.of("nether_fortress", "fortress", "ocean_monument", "monument",
            "woodland_mansion", "mansion", "endcity", "end_city", "jungle_temple", "jungle_pyramid");

    private WorldSearches() {}

    /** A ray that a plugin describes step by step. What it says last counts. */
    @SuppressWarnings("unchecked")
    public static RayTraceResult rayTrace(HostWorld self, Consumer<PositionedRayTraceConfigurationBuilder> describe) {
        Map<String, Object> said = new HashMap<>();
        describe.accept((PositionedRayTraceConfigurationBuilder) Proxy.newProxyInstance(WorldSearches.class.getClassLoader(),
                new Class<?>[] {PositionedRayTraceConfigurationBuilder.class}, (ray, method, values) -> {
                    if (method.getDeclaringClass() == Object.class) {
                        return method.invoke(said, values);
                    }
                    said.put(method.getName(), values.length == 1 ? values[0] : values);
                    return ray;
                }));
        if (!(said.get("start") instanceof Location start) || !(said.get("direction") instanceof Vector direction)
                || !(said.get("targets") instanceof Object[] targets)) {
            throw new IllegalStateException("a ray needs a start, a direction and targets");
        }
        double distance = (double) said.getOrDefault("maxDistance", 0.0);
        double size = (double) said.getOrDefault("raySize", 0.0);
        FluidCollisionMode fluids = (FluidCollisionMode) said.getOrDefault("fluidCollisionMode", FluidCollisionMode.NEVER);
        boolean passable = said.get("blockCollisionMode") instanceof BlockCollisionMode mode
                ? mode == BlockCollisionMode.COLLIDER : (boolean) said.getOrDefault("ignorePassableBlocks", false);
        Set<Object> wanted = new HashSet<>(Arrays.asList((Object[]) targets[1]));
        wanted.add(targets[0]);
        Predicate<? super Entity> entities = (Predicate<? super Entity>) said.get("entityFilter");
        Predicate<? super Block> blocks = (Predicate<? super Block>) said.get("blockFilter");
        if (!wanted.contains(RayTraceTarget.ENTITY)) {
            return self.rayTraceBlocks(start, direction, distance, fluids, passable, blocks);
        }
        return wanted.contains(RayTraceTarget.BLOCK)
                ? self.rayTrace(start, direction, distance, fluids, passable, size, entities, blocks)
                : self.rayTraceEntities(start, direction, distance, size, entities);
    }

    private record Place<T>(T what, Location where) {}

    public record FoundStructure(Structure getStructure, Location getLocation) implements StructureSearchResult {}

    public record FoundBiome(Biome getBiome, Location getLocation) implements BiomeSearchResult {}

    public record Piece(BoundingBox getBoundingBox) implements StructurePiece {}

    /** What plugins keep with a structure lasts as long as they hold it. */
    public record Ruin(Structure getStructure, BoundingBox getBoundingBox, Collection<StructurePiece> getPieces,
            PersistentDataContainer getPersistentDataContainer) implements GeneratedStructure {}

    public static Object find(HostWorld self, Location at, String what, Compound question) {
        return NbtReader.network(Live.core().worldFind(Places.toWire(at.getWorld() == null ? Places.in(self, at) : at), what,
                NbtWriter.network(question)));
    }

    static Compound question(Collection<String> names, int radius) {
        return Compound.builder().put("names", List.copyOf(names)).put("radius", radius).build();
    }

    private static <T extends Keyed> Place<T> place(HostWorld self, Object found, Registry<T> registry) {
        if (!(found instanceof Compound place) || place.isEmpty()) {
            return null;
        }
        return new Place<>(registry.get(NamespacedKey.fromString(place.string("name"))), location(self, place));
    }

    static Location location(HostWorld self, Compound place) {
        int[] at = (int[]) place.get("pos");
        return new Location(self, at[0], at[1], at[2]);
    }

    private static Registry<Structure> structures() {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.STRUCTURE);
    }

    /** The structures behind a name, which may be that of a family. */
    private static List<Structure> behind(Collection<String> names) {
        return structures().stream().filter(structure -> {
            String own = structures().getKeyOrThrow(structure).toString();
            return names.stream().anyMatch(name -> name.startsWith("#") ? own.startsWith(name.substring(1)) : own.equals(name));
        }).toList();
    }

    /** What to look for, unless somebody knows the place already. */
    private record Hunt(Collection<String> names, int chunks, boolean unexplored, FoundStructure known) {}

    /** Plugins may have a say in the searches of others. It is null when there is to be none. */
    private static Hunt hunt(HostWorld self, Location from, Collection<String> names, int chunks, boolean unexplored) {
        if (!SearchEvents.heard()) {
            return new Hunt(names, chunks, unexplored, null);
        }
        List<Structure> usual = behind(names);
        StructuresLocateEvent event = SearchEvents.ask(Places.in(self, from), usual, chunks, unexplored);
        if (event.isCancelled()) {
            return null;
        }
        boolean same = event.getStructures().equals(usual);
        return new Hunt(same ? names : SearchEvents.names(event.getStructures()), event.getRadius(), event.shouldFindUnexplored(),
                event.getResult() == null ? null
                        : new FoundStructure(event.getResult().structure(), event.getResult().pos().toLocation(self)));
    }

    private static StructureSearchResult nearest(
            HostWorld self, Location from, Collection<String> names, int chunks, boolean unexplored) {
        Hunt hunt = hunt(self, from, names, chunks, unexplored);
        if (hunt == null) {
            return null;
        }
        return hunt.known() != null ? hunt.known() : nearest(self, from, hunt.names(), hunt.chunks());
    }

    private static StructureSearchResult nearest(HostWorld self, Location from, Collection<String> names, int chunks) {
        Place<Structure> found = names.isEmpty() ? null
                : place(self, find(self, from, "structure", question(names, Math.multiplyExact(Math.min(chunks, 1 << 20), CHUNK))), structures());
        return found == null ? null : new FoundStructure(found.what(), found.where());
    }

    public static StructureSearchResult locateNearestStructure(
            HostWorld self, Location from, Structure structure, int radius, boolean unexplored) {
        return nearest(self, from, names(structure), radius, unexplored);
    }

    public static StructureSearchResult locateNearestStructure(
            HostWorld self, Location from, StructureType type, int radius, boolean unexplored) {
        return nearest(self, from, names(type), radius, unexplored);
    }

    @SuppressWarnings("deprecation")
    public static Location locateNearestStructure(
            HostWorld self, Location from, org.bukkit.StructureType type, int radius, boolean unexplored) {
        StructureSearchResult found = nearest(self, from, names(type), radius, unexplored);
        return found == null ? null : found.getLocation();
    }

    private static List<String> names(Structure structure) {
        return List.of(structures().getKeyOrThrow(structure).toString());
    }

    private static List<String> names(StructureType type) {
        return SearchEvents.names(structures().stream().filter(each -> each.getStructureType() == type).toList());
    }

    @SuppressWarnings("deprecation")
    private static List<String> names(org.bukkit.StructureType type) {
        String name = type.getName().toLowerCase(Locale.ROOT);
        String known = RENAMED.getOrDefault(name, name);
        return List.of((FAMILIES.contains(known) ? "#minecraft:" : "minecraft:") + known);
    }

    public static ItemStack explorerMap(
            HostWorld self, Location from, Structure structure, MapCursor.Type icon, int radius, boolean unexplored) {
        return explorerMap(self, from, names(structure), icon, radius, unexplored);
    }

    public static ItemStack explorerMap(
            HostWorld self, Location from, StructureType type, MapCursor.Type icon, int radius, boolean unexplored) {
        return explorerMap(self, from, names(type), icon, radius, unexplored);
    }

    /** This form never answers with nothing. Without a structure the map stays empty, as in chests. */
    @SuppressWarnings("deprecation")
    public static ItemStack explorerMap(
            HostWorld self, Location from, org.bukkit.StructureType type, int radius, boolean unexplored) {
        ItemStack map = explorerMap(self, from, names(type), type.getMapIcon(), radius, unexplored);
        return map == null ? new ItemStack(Material.MAP) : map;
    }

    private static ItemStack explorerMap(
            HostWorld self, Location from, List<String> names, MapCursor.Type icon, int chunks, boolean unexplored) {
        String mark = icon.getKey().toString();
        Hunt hunt = hunt(self, from, names, chunks, unexplored);
        if (hunt == null) {
            return null;
        }
        Location known = hunt.known() == null ? null : hunt.known().getLocation();
        Object map = find(self, Places.in(self, from), "treasure", Compound.builder()
                .put("names", SearchEvents.names(behind(hunt.names()))).put("radius", hunt.chunks()).put("fresh", Nbt.flag(hunt.unexplored()))
                .put("pos", known == null ? null : new int[] {known.getBlockX(), known.getBlockY(), known.getBlockZ()})
                .put("decoration", mark).put("zoom", MapView.Scale.NORMAL.getValue()).build());
        return map instanceof Compound item && !item.isEmpty() ? Stacks.fromForeign(item) : null;
    }

    public static BiomeSearchResult locateNearestBiome(
            HostWorld self, Location from, int radius, int horizontal, int vertical, Biome... biomes) {
        Registry<Biome> registry = RegistryAccess.registryAccess().getRegistry(RegistryKey.BIOME);
        Place<Biome> found = biomes.length == 0 ? null : place(self, find(self, from, "biome",
                question(Arrays.stream(biomes).map(biome -> registry.getKeyOrThrow(biome).toString()).toList(), radius)), registry);
        return found == null ? null : new FoundBiome(found.what(), found.where());
    }

    private static BoundingBox box(int[] corners) {
        return corners == null || corners.length != BOX ? new BoundingBox()
                : new BoundingBox(corners[0], corners[1], corners[2], corners[3] + 1, corners[4] + 1, corners[5] + 1);
    }

    private static Collection<GeneratedStructure> ruins(HostWorld self, Location at, boolean chunk, Structure wanted) {
        Compound question = Compound.builder().put("chunk", Nbt.flag(chunk)).put("names", wanted == null ? List.of()
                : List.of(structures().getKeyOrThrow(wanted).toString())).build();
        List<GeneratedStructure> found = new ArrayList<>();
        for (Object each : Nbt.list(find(self, at, "ruins", question))) {
            Compound ruin = (Compound) each;
            List<StructurePiece> pieces = new ArrayList<>();
            for (Object piece : ruin.list("pieces")) {
                pieces.add(new Piece(box((int[]) piece)));
            }
            Structure structure = structures().get(NamespacedKey.fromString(ruin.string("name")));
            if (structure != null) {
                found.add(new Ruin(structure, box((int[]) ruin.get("box")), pieces, DataContainer.of(Compound.EMPTY)));
            }
        }
        return found;
    }

    private static Location middleOf(HostWorld self, int x, int z) {
        return new Location(self, x * (double) CHUNK, self.getMinHeight(), z * (double) CHUNK);
    }

    public static Collection<GeneratedStructure> getStructures(HostWorld self, int x, int z) {
        return ruins(self, middleOf(self, x, z), true, null);
    }

    public static Collection<GeneratedStructure> getStructures(HostWorld self, int x, int z, Structure structure) {
        return ruins(self, middleOf(self, x, z), true, structure);
    }

    public static boolean hasStructureAt(HostWorld self, Position at, Structure structure) {
        return !ruins(self, at.toLocation(self), false, structure).isEmpty();
    }

    public static Location findLightningRod(HostWorld self, Location at) {
        return find(self, at, "rod", Compound.EMPTY) instanceof Compound rod && !rod.isEmpty() ? location(self, rod) : null;
    }

    /** Lightning goes for the rod, then for the ground. */
    public static Location findLightningTarget(HostWorld self, Location at) {
        Location rod = findLightningRod(self, at);
        return rod != null ? rod.add(0, 1, 0) : self.getHighestBlockAt(at).getLocation().add(0, 1, 0);
    }
}
