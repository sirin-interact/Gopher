package gopher.value.storage;

import gopher.value.nbt.Compound;
import gopher.value.registry.PatternCodes;
import java.util.ArrayList;
import java.util.List;

/** Numbers and short codes that banners used before 1.20.5. */
final class OldColors {
    private static final List<String> COLORS = List.of("white", "orange", "magenta", "light_blue", "yellow", "lime",
            "pink", "gray", "light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black");

    private OldColors() {}

    static String byId(int id) {
        return COLORS.get(Math.clamp(id, 0, COLORS.size() - 1));
    }

    static List<Object> patterns(List<?> old) {
        List<Object> patterns = new ArrayList<>();
        for (Object element : old) {
            Compound layer = (Compound) element;
            String pattern = PatternCodes.pattern(layer.string("Pattern"));
            if (pattern != null) {
                patterns.add(Compound.builder().put("pattern", "minecraft:" + pattern)
                        .put("color", byId(layer.integer("Color", 0))).build());
            }
        }
        return patterns;
    }
}
