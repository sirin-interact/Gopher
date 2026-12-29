package gopher.live.map;

import gopher.boot.HostContext;
import gopher.gen.MapCrowd;
import gopher.gen.MapInfo;
import gopher.gen.MapLook;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.server.MapInitializeEvent;
import org.bukkit.map.MapView;

/** The maps that plugins have heard of. Their data is in the core, their renderers are here. */
public final class Maps {
    /** Who looked at which map in a tick. */
    private record Crowds(int tick, Map<Integer, List<Player>> byMap) {}

    private final Map<Integer, HostMapView> views = new ConcurrentHashMap<>();
    private volatile Crowds crowds;

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(HostMapView.CLASS).extending(HostMapView.class.getName()));
        synthesizer.register(ClassSpec.named(HostMapCanvas.CLASS).extending(HostMapCanvas.class.getName()));
        synthesizer.register(ClassSpec.named(LandRenderer.CLASS).extending(LandRenderer.class.getName()));
    }

    /** The map with a number, or null when there is none. */
    public MapView byId(int id) {
        HostMapView known = views.get(id);
        if (known != null) {
            return known;
        }
        MapInfo info = Live.core().mapInfo(id);
        return info == null ? null : begin(info);
    }

    /** A map of the land around a place, which shows nobody and stays empty until somebody walks there with it. */
    public MapView create(int world, double x, double z, int scale) {
        return begin(Live.core().mapCreate(world, x, z, scale));
    }

    /** The view of a map that exists. */
    public HostMapView begin(int id) {
        HostMapView known = views.get(id);
        return known != null ? known : begin(Live.core().mapInfo(id));
    }

    /** Lets plugins know of a map once. */
    public HostMapView begin(MapInfo info) {
        HostMapView known = views.get(info.id());
        if (known != null) {
            return known;
        }
        HostMapView view = HostMapView.of(info);
        HostMapView earlier = views.putIfAbsent(info.id(), view);
        if (earlier != null) {
            return earlier;
        }
        if (MapInitializeEvent.getHandlerList().getRegisteredListeners().length > 0) {
            Runnable call = () -> Bukkit.getPluginManager().callEvent(new MapInitializeEvent(view));
            if (Live.onServerThread()) {
                call.run();
            } else {
                Live.nextTick(call);
            }
        }
        return view;
    }

    /** Everybody who has the map with him or sees it. Plugins ask often, also from their own threads, so one answer has to do for a tick. */
    public List<Player> crowd(int id) {
        int now = Live.tick();
        Crowds known = crowds;
        if (known == null || known.tick != now) {
            Map<Integer, List<Player>> byMap = new HashMap<>();
            for (MapCrowd crowd : Live.core().mapCrowds()) {
                byMap.put(crowd.id(), Arrays.stream(crowd.players()).mapToObj(Maps::player).filter(Objects::nonNull).toList());
            }
            known = new Crowds(now, byMap);
            crowds = known;
        }
        return known.byMap.getOrDefault(id, List.of());
    }

    /** Draws what plugins have taken over. */
    public void render(List<MapLook> looks) {
        for (MapLook look : looks) {
            HostMapView view = views.get(look.id());
            if (view != null) {
                view.render(look.all(), look.fresh());
            }
        }
    }

    static HostMapCanvas canvas(HostMapView view) {
        HostMapCanvas canvas = HostContext.current().synthesizer().create(HostMapCanvas.CLASS);
        canvas.begin(view);
        return canvas;
    }

    static Player player(int id) {
        return Live.entities().byId(id) instanceof Player player ? player : null;
    }
}
