package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.gen.MapLook;
import gopher.live.core.CoreExtras;
import gopher.live.core.CoreExtras.Stroke;
import java.util.Arrays;
import java.util.List;
import java.util.Random;
import org.bukkit.entity.Player;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapRenderer;
import org.bukkit.map.MapView;

/** What plugins draw on maps. */
@SuppressWarnings({"deprecation", "removal"})
final class MapChecks {
    private static final int SIDE = 128;

    private MapChecks() {}

    /** The core gets the smallest area that has every change in it, and nothing when the picture stays as it was. */
    public static void onlyWhatChangesIsPainted() {
        Player alice = player("Alice");
        MapView map = Live.maps().byId(CoreExtras.MAP);
        byte[] wanted = new byte[SIDE * SIDE];
        byte[] cursor = {0};
        MapRenderer renderer = new MapRenderer(false) {
            @Override
            public void render(MapView view, MapCanvas canvas, Player player) {
                for (int i = 0; i < wanted.length; i++) {
                    canvas.setPixel(i % SIDE, i / SIDE, wanted[i]);
                }
                while (canvas.getCursors().size() > 0) {
                    canvas.getCursors().removeCursor(canvas.getCursors().getCursor(0));
                }
                canvas.getCursors().addCursor(new MapCursor(cursor[0], (byte) 0, (byte) 0, MapCursor.Type.PLAYER, true));
            }
        };
        List.copyOf(map.getRenderers()).forEach(map::removeRenderer);
        map.addRenderer(renderer);
        byte[] shown = new byte[SIDE * SIDE];
        List<Stroke> strokes = core.extras().strokes;
        strokes.clear();
        List<MapLook> look = List.of(new MapLook(CoreExtras.MAP, new int[] {alice.getEntityId()}, new int[0]));
        Random random = new Random(5);
        for (int step = 0; step < 400; step++) {
            boolean moved = random.nextInt(4) == 0;
            if (moved) {
                cursor[0]++;
            }
            int dots = random.nextInt(4);
            for (int i = 0; i < dots; i++) {
                int at = random.nextInt(3) == 0 ? new int[] {0, SIDE - 1, SIDE * (SIDE - 1), SIDE * SIDE - 1}[random.nextInt(4)]
                        : random.nextInt(wanted.length);
                wanted[at] = (byte) (1 + random.nextInt(100));
            }
            Live.maps().render(look);
            int left = SIDE;
            int right = 0;
            int top = SIDE;
            int end = 0;
            for (int i = 0; i < wanted.length; i++) {
                if (wanted[i] != shown[i]) {
                    left = Math.min(left, i % SIDE);
                    right = Math.max(right, i % SIDE + 1);
                    top = Math.min(top, i / SIDE);
                    end = i / SIDE + 1;
                }
            }
            if (step == 0) { // somebody new sees all of it
                left = top = 0;
                right = end = SIDE;
            }
            if (right == 0) {
                same(moved ? 1 : 0, strokes.size());
                holds(!moved || strokes.getFirst().marked() && strokes.getFirst().pixels().length == 0, "only the marks");
            } else {
                same(1, strokes.size());
                Stroke stroke = strokes.getFirst();
                same(List.of(left, top, right - left, end - top), List.of(stroke.x(), stroke.y(), stroke.width(), stroke.height()));
                same(step == 0 || moved, stroke.marked());
                for (int row = 0; row < stroke.height(); row++) {
                    System.arraycopy(stroke.pixels(), row * stroke.width(), shown, (stroke.y() + row) * SIDE + stroke.x(), stroke.width());
                }
            }
            holds(Arrays.equals(wanted, shown), "the picture in step " + step);
            strokes.clear();
        }
        map.removeRenderer(renderer);
    }
}
