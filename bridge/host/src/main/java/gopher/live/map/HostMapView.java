package gopher.live.map;

import gopher.boot.HostContext;
import gopher.gen.MapInfo;
import gopher.gen.MapMark;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.nms.Internals;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.function.UnaryOperator;
import java.util.logging.Level;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapRenderer;
import org.bukkit.map.MapView;

/** A map of the core with the renderers that plugins have given it. */
public abstract class HostMapView implements MapView {
    static final String CLASS = "org.bukkit.craftbukkit.map.CraftMapView";
    private static final int SIDE = HostMapCanvas.SIDE;
    private static final int EVERYBODY = -1;
    private static final int BY_SERVER = 0;
    private static final int BY_PLUGINS = 1;
    private static final int FOR_EACH = 2;

    /** What clients have of a map. */
    private static final class Picture {
        private byte[] pixels = new byte[SIDE * SIDE];
        private List<MapMark> marks = List.of();
    }

    private int id;
    private final List<MapRenderer> renderers = new CopyOnWriteArrayList<>();
    private final Map<MapRenderer, Map<Object, HostMapCanvas>> canvases = new ConcurrentHashMap<>();
    private final Map<Player, Picture> shown = new HashMap<>();
    private Picture shownToAll;
    private byte[] spare = new byte[SIDE * SIDE];

    static HostMapView of(MapInfo info) {
        HostMapView view = HostContext.current().synthesizer().create(CLASS);
        view.id = info.id();
        view.renderers.add(LandRenderer.create());
        Internals.mapChanged(view, info);
        return view;
    }

    private MapInfo info() {
        MapInfo info = Live.core().mapInfo(id);
        if (info == null) {
            throw new IllegalStateException("The map " + id + " is gone");
        }
        return info;
    }

    private void change(UnaryOperator<MapInfo> change) {
        MapInfo changed = change.apply(info());
        Live.core().mapSet(changed);
        Internals.mapChanged(this, changed);
    }

    @Override
    public int getId() {
        return id;
    }

    @Override
    public boolean isVirtual() {
        return !renderers.isEmpty() && !(renderers.getFirst() instanceof LandRenderer);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Scale getScale() {
        return Scale.valueOf((byte) info().scale());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setScale(Scale scale) {
        int number = Objects.requireNonNull(scale, "scale").getValue();
        change(i -> new MapInfo(id, i.w(), i.x(), i.z(), number, i.tracking(), i.unlimited(), i.locked()));
    }

    @Override
    public int getCenterX() {
        return info().x();
    }

    @Override
    public int getCenterZ() {
        return info().z();
    }

    @Override
    public void setCenterX(int x) {
        change(i -> new MapInfo(id, i.w(), x, i.z(), i.scale(), i.tracking(), i.unlimited(), i.locked()));
    }

    @Override
    public void setCenterZ(int z) {
        change(i -> new MapInfo(id, i.w(), i.x(), z, i.scale(), i.tracking(), i.unlimited(), i.locked()));
    }

    @Override
    public World getWorld() {
        return Live.worlds().byId(info().w());
    }

    @Override
    public void setWorld(World world) {
        int number = ((HostWorld) world).id();
        change(i -> new MapInfo(id, number, i.x(), i.z(), i.scale(), i.tracking(), i.unlimited(), i.locked()));
    }

    @Override
    public boolean isTrackingPosition() {
        return info().tracking();
    }

    @Override
    public void setTrackingPosition(boolean on) {
        change(i -> new MapInfo(id, i.w(), i.x(), i.z(), i.scale(), on, i.unlimited(), i.locked()));
    }

    @Override
    public boolean isUnlimitedTracking() {
        return info().unlimited();
    }

    @Override
    public void setUnlimitedTracking(boolean on) {
        change(i -> new MapInfo(id, i.w(), i.x(), i.z(), i.scale(), i.tracking(), on, i.locked()));
    }

    @Override
    public boolean isLocked() {
        return info().locked();
    }

    @Override
    public void setLocked(boolean on) {
        change(i -> new MapInfo(id, i.w(), i.x(), i.z(), i.scale(), i.tracking(), i.unlimited(), on));
    }

    // ---- renderers ----

    @Override
    public List<MapRenderer> getRenderers() {
        return new ArrayList<>(renderers);
    }

    @Override
    public void addRenderer(MapRenderer renderer) {
        if (!renderers.contains(Objects.requireNonNull(renderer, "renderer"))) {
            renderers.add(renderer);
            renderer.initialize(this);
            cover();
        }
    }

    @Override
    public boolean removeRenderer(MapRenderer renderer) {
        if (!renderers.remove(renderer)) {
            return false;
        }
        canvases.remove(renderer);
        cover();
        return true;
    }

    public boolean isContextual() {
        return looksDifferent();
    }

    /** Whether some renderer draws another picture for each player. */
    public boolean looksDifferent() {
        return renderers.stream().anyMatch(MapRenderer::isContextual);
    }

    private boolean isPlain() {
        return renderers.size() == 1 && renderers.getFirst() instanceof LandRenderer;
    }

    /** Tells the core who draws now. */
    private void cover() {
        boolean land = renderers.stream().anyMatch(LandRenderer.class::isInstance);
        Live.core().mapCover(id, isPlain() ? BY_SERVER : isContextual() ? FOR_EACH : BY_PLUGINS, land);
        synchronized (this) {
            shownToAll = null;
            shown.clear();
        }
    }

    // ---- drawing ----

    synchronized void render(int[] all, int[] fresh) {
        if (isPlain()) {
            return;
        }
        if (!isContextual()) {
            Player player = Maps.player(all[0]);
            if (player != null) {
                Picture last = shownToAll;
                shownToAll = last == null ? new Picture() : last;
                draw(player, EVERYBODY, shownToAll, last == null);
            }
            return;
        }
        for (int number : fresh) {
            shown.remove(Maps.player(number));
        }
        for (int number : all) {
            Player player = Maps.player(number);
            if (player != null) {
                Picture last = shown.get(player);
                draw(player, number, last == null ? newPicture(player) : last, last == null);
            }
        }
    }

    private Picture newPicture(Player player) {
        shown.keySet().removeIf(other -> !Live.players().isCurrent(other));
        canvases.values().forEach(drawn ->
                drawn.keySet().removeIf(other -> other instanceof Player gone && !Live.players().isCurrent(gone)));
        Picture picture = new Picture();
        shown.put(player, picture);
        return picture;
    }

    /** Lets all renderers draw and sends what has changed. */
    private void draw(Player player, int to, Picture last, boolean whole) {
        byte[] now = spare;
        List<MapMark> marks = compose(player, now, to != EVERYBODY);
        boolean marked = whole || !Cursors.same(marks, last.marks);
        spare = last.pixels;
        last.pixels = now;
        last.marks = marks;
        int top = whole ? 0 : Math.max(0, Arrays.mismatch(now, spare) / SIDE);
        int left = 0;
        int right = SIDE;
        int end = SIDE;
        if (!whole) {
            if (Arrays.equals(now, spare)) {
                if (marked) {
                    Live.core().mapPaint(id, to, 0, 0, 0, 0, new byte[0], true, marks);
                }
                return;
            }
            while (Arrays.equals(now, (end - 1) * SIDE, end * SIDE, spare, (end - 1) * SIDE, end * SIDE)) {
                end--;
            }
            left = SIDE;
            right = 0;
            for (int row = top; row < end; row++) {
                int from = row * SIDE;
                int first = Arrays.mismatch(now, from, from + SIDE, spare, from, from + SIDE);
                if (first < 0) {
                    continue;
                }
                left = Math.min(left, first);
                for (int x = SIDE; x > right; x--) {
                    if (now[from + x - 1] != spare[from + x - 1]) {
                        right = x;
                        break;
                    }
                }
            }
        }
        int width = right - left;
        byte[] area = new byte[width * (end - top)];
        for (int row = top; row < end; row++) {
            System.arraycopy(now, row * SIDE + left, area, (row - top) * width, width);
        }
        Live.core().mapPaint(id, to, left, top, width, end - top, area, marked, marks);
    }

    /** The core adds its own marks to a picture that everybody sees. */
    private List<MapMark> compose(Player player, byte[] picture, boolean withOwn) {
        Arrays.fill(picture, (byte) 0);
        List<MapMark> marks = new ArrayList<>();
        for (MapRenderer renderer : renderers) {
            HostMapCanvas canvas = canvases.computeIfAbsent(renderer, r -> new ConcurrentHashMap<>())
                    .computeIfAbsent(renderer.isContextual() ? player : EVERYBODY, key -> Maps.canvas(this));
            canvas.base(picture);
            try {
                renderer.render(this, (MapCanvas) canvas, player);
            } catch (Exception | LinkageError e) {
                Live.logger().log(Level.SEVERE, "Could not render map using renderer " + renderer.getClass().getName(), e);
            }
            canvas.drawOn(picture);
            if (!withOwn && renderer instanceof LandRenderer) {
                continue;
            }
            for (int i = 0; i < canvas.getCursors().size(); i++) {
                MapCursor cursor = canvas.getCursors().getCursor(i);
                if (cursor.isVisible()) {
                    marks.add(Cursors.toWire(cursor));
                }
            }
        }
        return marks;
    }

    /** What a player sees on the map now. */
    public synchronized byte[] picture(Player player, List<MapCursor> cursors) {
        byte[] picture = new byte[SIDE * SIDE];
        compose(player, picture, true).forEach(mark -> cursors.add(Cursors.of(mark)));
        return picture;
    }

    /** Sends the whole map at once. */
    public synchronized void send(Player player) {
        if (isPlain()) {
            Live.core().playerMap(player.getEntityId(), id);
            return;
        }
        byte[] picture = new byte[SIDE * SIDE];
        List<MapMark> marks = compose(player, picture, true);
        Live.core().mapPaint(id, player.getEntityId(), 0, 0, SIDE, SIDE, picture, true, marks);
    }
}
