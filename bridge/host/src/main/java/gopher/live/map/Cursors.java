package gopher.live.map;

import gopher.gen.MapMark;
import gopher.value.Values;
import gopher.value.text.Texts;
import java.util.Arrays;
import java.util.List;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.map.MapCursor;

/** Marks on maps in both forms. */
final class Cursors {
    private static final int TURNS = 16;

    private Cursors() {}

    private static List<String> names() {
        return Values.current().shapes().vocabulary().names("map_decoration_type");
    }

    static MapCursor of(MapMark mark) {
        MapCursor.Type type = Registry.MAP_DECORATION_TYPE.get(NamespacedKey.fromString(names().get(mark.type())));
        return new MapCursor(mark.x(), mark.y(), (byte) mark.turn(), type == null ? MapCursor.Type.PLAYER : type, true,
                mark.name() == null ? null : Texts.fromBytes(mark.name()));
    }

    static MapMark toWire(MapCursor cursor) {
        return new MapMark(names().indexOf(cursor.getType().getKey().toString()), cursor.getX(), cursor.getY(),
                cursor.getDirection() & TURNS - 1, cursor.caption() == null ? null : Texts.toBytes(cursor.caption()));
    }

    static boolean same(List<MapMark> some, List<MapMark> others) {
        if (some.size() != others.size()) {
            return false;
        }
        for (int i = 0; i < some.size(); i++) {
            MapMark a = some.get(i);
            MapMark b = others.get(i);
            if (a.type() != b.type() || a.x() != b.x() || a.y() != b.y() || a.turn() != b.turn()
                    || !Arrays.equals(a.name(), b.name())) {
                return false;
            }
        }
        return true;
    }
}
