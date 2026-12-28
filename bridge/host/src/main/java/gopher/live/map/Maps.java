package gopher.live.map;

import gopher.boot.HostContext;
import gopher.gen.MapInfo;
import gopher.gen.MapLook;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.server.MapInitializeEvent;
import org.bukkit.map.MapView;

/** The maps that plugins have heard of. Their data is in the core, their renderers are here. */
public final class Maps {
    private final Map<Integer, HostMapView> views = new ConcurrentHashMap<>();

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
        return Live.core().mapInfo(id) == null ? null : begin(id);
    }

    /** A map of the land around a place, which shows nobody and stays empty until somebody walks there with it. */
    public MapView create(int world, double x, double z, int scale) {
        MapInfo made = Live.core().mapCreate(world, x, z, scale);
        return begin(made.id());
    }

    /** Lets plugins know of a map once. */
    public HostMapView begin(int id) {
        HostMapView view = HostMapView.of(id);
        HostMapView earlier = views.putIfAbsent(id, view);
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
