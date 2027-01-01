package gopher.live.world;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.entity.poi.PoiSearchResult;
import io.papermc.paper.entity.poi.PoiType;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Predicate;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/** Looks for blocks that villagers care about. Older versions of the API have no names for them. */
public final class NewerSearches {
    private NewerSearches() {}

    public record Interest(PoiType poiType, Location location) implements PoiSearchResult {}

    private static String nameOf(PoiType.Occupancy occupancy) {
        return occupancy == PoiType.Occupancy.HAS_SPACE ? "free" : occupancy == PoiType.Occupancy.IS_OCCUPIED ? "taken" : "";
    }

    private static List<PoiSearchResult> interests(
            HostWorld self, Location from, Predicate<PoiType> wanted, int radius, PoiType.Occupancy occupancy) {
        Registry<PoiType> types = RegistryAccess.registryAccess().getRegistry(RegistryKey.POINT_OF_INTEREST_TYPE);
        List<String> names = types.stream().filter(wanted).map(type -> types.getKeyOrThrow(type).toString()).toList();
        List<PoiSearchResult> found = new ArrayList<>();
        for (Object place : Nbt.list(WorldSearches.find(self, from, "interests",
                WorldSearches.question(names, radius).with("occupancy", nameOf(occupancy))))) {
            found.add(new Interest(types.get(NamespacedKey.fromString(((Compound) place).string("name"))),
                    WorldSearches.location(self, (Compound) place)));
        }
        return found;
    }

    public static Location locateNearestPoi(
            HostWorld self, Location from, PoiType type, int radius, PoiType.Occupancy occupancy) {
        List<PoiSearchResult> found = interests(self, from, type::equals, radius, occupancy);
        return found.isEmpty() ? null : found.getFirst().location();
    }

    public static List<PoiSearchResult> locateAllPoiInRange(HostWorld self, Location from, Predicate<PoiType> wanted,
            int radius, PoiType.Occupancy occupancy) {
        return interests(self, from, wanted, radius, occupancy);
    }
}
