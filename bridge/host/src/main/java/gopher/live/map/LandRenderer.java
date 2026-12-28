package gopher.live.map;

import gopher.boot.HostContext;
import gopher.gen.MapLand;
import gopher.gen.MapMark;
import gopher.live.Live;
import org.bukkit.entity.Player;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapRenderer;
import org.bukkit.map.MapView;

/** The renderer that every map has at first. It draws the land, which the core keeps. */
public abstract class LandRenderer extends MapRenderer {
    static final String CLASS = "org.bukkit.craftbukkit.map.CraftMapRenderer";
    private static final int NOTHING_YET = -1;

    private long edition = NOTHING_YET;

    public LandRenderer() {
        super(false);
    }

    static LandRenderer create() {
        return HostContext.current().synthesizer().create(CLASS);
    }

    @Override
    public void render(MapView map, MapCanvas canvas, Player player) {
        HostMapCanvas target = (HostMapCanvas) canvas;
        MapLand land = Live.core().mapLand(map.getId(), target.isBlank() ? NOTHING_YET : edition);
        edition = land.edition();
        if (land.pixels().length > 0) {
            target.fill(land.pixels());
        }
        for (int i = target.getCursors().size(); i > 0; i--) {
            target.getCursors().removeCursor(target.getCursors().getCursor(0));
        }
        for (MapMark mark : land.marks()) {
            target.getCursors().addCursor(Cursors.of(mark));
        }
    }
}
