package gopher.value.registry;

import com.google.common.collect.BiMap;
import com.google.common.collect.ImmutableBiMap;

/** The short codes of banner patterns, which old items and an old method of the API use. */
public final class PatternCodes {
    private static final BiMap<String, String> CODES = ImmutableBiMap.<String, String>builder()
            .put("b", "base").put("bl", "square_bottom_left").put("br", "square_bottom_right")
            .put("tl", "square_top_left").put("tr", "square_top_right").put("bs", "stripe_bottom")
            .put("ts", "stripe_top").put("ls", "stripe_left").put("rs", "stripe_right").put("cs", "stripe_center")
            .put("ms", "stripe_middle").put("drs", "stripe_downright").put("dls", "stripe_downleft")
            .put("ss", "small_stripes").put("cr", "cross").put("sc", "straight_cross").put("bt", "triangle_bottom")
            .put("tt", "triangle_top").put("bts", "triangles_bottom").put("tts", "triangles_top")
            .put("ld", "diagonal_left").put("rd", "diagonal_up_right").put("lud", "diagonal_up_left")
            .put("rud", "diagonal_right").put("mc", "circle").put("mr", "rhombus").put("vh", "half_vertical")
            .put("hh", "half_horizontal").put("vhr", "half_vertical_right").put("hhb", "half_horizontal_bottom")
            .put("bo", "border").put("cbo", "curly_border").put("gra", "gradient").put("gru", "gradient_up")
            .put("bri", "bricks").put("glb", "globe").put("cre", "creeper").put("sku", "skull").put("flo", "flower")
            .put("moj", "mojang").put("pig", "piglin").build();

    private PatternCodes() {}

    /** Patterns that came later have no code, so their name serves as one. */
    static String code(String pattern) {
        return CODES.inverse().getOrDefault(pattern, pattern);
    }

    /** The pattern with this code, or null. */
    public static String pattern(String code) {
        return CODES.get(code);
    }
}
