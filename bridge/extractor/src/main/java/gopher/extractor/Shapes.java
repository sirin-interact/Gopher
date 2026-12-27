package gopher.extractor;

import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.get;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;

/** Distinct collision and outline shapes as lists of boxes. */
final class Shapes {
    private static final String[] BOX_FIELDS = {"minX", "minY", "minZ", "maxX", "maxY", "maxZ"};

    private final Pack.Table table;
    private final Map<List<Double>, Integer> rows = new HashMap<>();
    private final Map<Object, Integer> known = new IdentityHashMap<>();

    Shapes(Pack pack) {
        table = pack.table("shape");
        row(new double[0]);
        row(new double[]{0, 0, 0, 1, 1, 1});
    }

    static double[] boxes(Object shape) {
        List<?> list = (List<?>) call(shape, "toAabbs");
        double[] out = new double[list.size() * BOX_FIELDS.length];
        int n = 0;
        for (Object box : list) {
            for (String field : BOX_FIELDS) {
                out[n++] = asDouble(get(box, field));
            }
        }
        return out;
    }

    /** Moves boxes back by a block offset and removes the rounding error this causes. */
    static double[] without(double[] boxes, double[] offset) {
        double[] out = new double[boxes.length];
        for (int i = 0; i < boxes.length; i++) {
            out[i] = Math.rint((boxes[i] - offset[i % 3]) * 1e9) / 1e9;
        }
        return out;
    }

    int row(Object shape) {
        return known.computeIfAbsent(shape, s -> row(boxes(s)));
    }

    int row(double[] boxes) {
        List<Double> key = new ArrayList<>(boxes.length);
        for (double value : boxes) {
            key.add(value == 0 ? 0.0 : value);
        }
        return rows.computeIfAbsent(key, k -> {
            table.float64s("boxes", boxes).end();
            return table.rows - 1;
        });
    }
}
