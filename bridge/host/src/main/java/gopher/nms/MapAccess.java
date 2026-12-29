package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.gen.MapInfo;
import gopher.live.Live;
import gopher.live.map.HostMapView;
import gopher.live.world.HostWorld;
import java.util.AbstractMap;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapView;

/** The official objects behind maps. The maps themselves are in the core. */
public final class MapAccess {
    private static final String SAVED = "world.level.saveddata.maps.MapItemSavedData";
    private static final String INDEX = "world.level.saveddata.maps.MapIndex";
    private static final String PICTURE = "org.bukkit.craftbukkit.map.RenderData";

    private MapAccess() {}

    /** The players who have a map with them or see it, as they are whenever somebody asks. */
    private static final class Crowd extends AbstractMap<Object, Object> {
        private final int id;

        Crowd(int id) {
            this.id = id;
        }

        @Override
        public Set<Map.Entry<Object, Object>> entrySet() {
            Map<Object, Object> now = new LinkedHashMap<>();
            for (Player player : Live.maps().crowd(id)) {
                now.put(Handles.player(player), null);
            }
            return Collections.unmodifiableMap(now).entrySet();
        }

        @Override
        public int size() {
            return Live.maps().crowd(id).size();
        }
    }

    /** Fills the field in which plugins look for the official map of a view. */
    static void adorn(HostMapView view, MapInfo info) {
        World world = Live.worlds().byId(info.w());
        Object dimension = world == null ? constant(type("world.level.Level"), "OVERWORLD")
                : call(Internals.hollow().levels().of(world), "dimension");
        adorn(view, create(type(SAVED), info.x(), info.z(), (byte) info.scale(), info.tracking(), info.unlimited(), info.locked(), dimension));
    }

    private static void adorn(HostMapView view, Object saved) {
        set(saved, "carriedByPlayers", new Crowd(view.getId()));
        set(view, "worldMap", saved);
    }

    public static Object of(Object level, Object number) {
        MapView view = Bukkit.getMap((int) call(number, "id"));
        return view == null ? null : get(view, "worldMap");
    }

    /** Plugins make the maps again that they miss, under the old number. */
    public static void put(Object level, Object number, Object saved) {
        World world = Bukkit.getWorld(Bridges.fromOfficialNamespacedKey(call(get(saved, "dimension"), "identifier")));
        HostWorld home = (HostWorld) (world == null ? LevelAccess.world(level) : world);
        MapInfo info = new MapInfo((int) call(number, "id"), home.id(), (int) get(saved, "centerX"), (int) get(saved, "centerZ"),
                (byte) get(saved, "scale"), (boolean) get(saved, "trackingPosition"), (boolean) get(saved, "unlimitedTracking"),
                (boolean) get(saved, "locked"));
        Live.core().mapPut(info, (byte[]) get(saved, "colors"));
        adorn(Live.maps().begin(info.id()), saved);
    }

    /** A store of saved data that only knows the number of the last map. */
    static Object store(Object server, Object registries) {
        Object store = allocate(type("world.level.storage.SavedDataStorage"));
        Hollow.fillCollections(store);
        set(store, "fixerUpper", get(server, "fixerUpper"));
        set(store, "registries", registries);
        return store;
    }

    public static Object saved(Object store, Object kind) {
        if (kind != constant(type(INDEX), "TYPE")) {
            return call(store, Grafts.REPLACED + "computeIfAbsent", kind);
        }
        Object index = Internals.hollow().maps();
        synchronized (index) {
            set(index, "lastMapId", Math.max((int) get(index, "lastMapId"), Live.core().mapLast()));
        }
        return index;
    }

    static Object index() {
        return create(type(INDEX));
    }

    /** Plugins look for this method in the class of the map itself. */
    public static boolean isContextual(Object map) {
        return ((HostMapView) map).looksDifferent();
    }

    public static Object render(Object view, Object player) {
        List<MapCursor> cursors = new ArrayList<>();
        Object picture = create(Official.named(PICTURE));
        set(picture, "buffer", ((HostMapView) view).picture((Player) player, cursors));
        set(picture, "cursors", cursors);
        return picture;
    }
}
