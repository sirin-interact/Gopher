package gopher.live.entity;

import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Color;
import org.bukkit.entity.Display;
import org.bukkit.entity.TextDisplay;
import org.bukkit.util.Transformation;
import org.joml.Matrix4f;
import org.joml.Quaternionf;
import org.joml.Vector3f;

/** Shown blocks, items and texts. */
public final class DisplayTraits {
    private static final String TRANSLATION = "Display.DATA_TRANSLATION_ID";
    private static final String SCALE = "Display.DATA_SCALE_ID";
    private static final String LEFT = "Display.DATA_LEFT_ROTATION_ID";
    private static final String RIGHT = "Display.DATA_RIGHT_ROTATION_ID";
    private static final String BRIGHTNESS = "Display.DATA_BRIGHTNESS_OVERRIDE_ID";
    private static final String GLOW = "Display.DATA_GLOW_COLOR_OVERRIDE_ID";
    private static final int NONE = -1;

    private DisplayTraits() {}

    private static float[] floats(HostEntity self, String field, float... absent) {
        List<Object> stored = Nbt.elements(self.field(field));
        if (stored == null || stored.size() != absent.length) {
            return absent;
        }
        float[] values = new float[absent.length];
        for (int i = 0; i < values.length; i++) {
            values[i] = ((Number) stored.get(i)).floatValue();
        }
        return values;
    }

    private static Vector3f vector(HostEntity self, String field, float absent) {
        float[] v = floats(self, field, absent, absent, absent);
        return new Vector3f(v[0], v[1], v[2]);
    }

    private static Quaternionf rotation(HostEntity self, String field) {
        float[] v = floats(self, field, 0, 0, 0, 1);
        return new Quaternionf(v[0], v[1], v[2], v[3]);
    }

    public static Transformation getTransformation(HostEntity self) {
        return new Transformation(vector(self, TRANSLATION, 0), rotation(self, LEFT), vector(self, SCALE, 1),
                rotation(self, RIGHT));
    }

    public static void setTransformation(HostEntity self, Transformation transformation) {
        Vector3f move = transformation.getTranslation();
        Vector3f scale = transformation.getScale();
        Quaternionf left = transformation.getLeftRotation();
        Quaternionf right = transformation.getRightRotation();
        self.field(TRANSLATION, List.of(move.x, move.y, move.z));
        self.field(SCALE, List.of(scale.x, scale.y, scale.z));
        self.field(LEFT, List.of(left.x, left.y, left.z, left.w));
        self.field(RIGHT, List.of(right.x, right.y, right.z, right.w));
    }

    /** The core takes the matrix apart, because clients want the parts. */
    public static void setTransformationMatrix(HostEntity self, Matrix4f matrix) {
        float[] rows = new float[16];
        new Matrix4f(matrix).transpose().get(rows);
        List<Float> values = new ArrayList<>();
        for (float value : rows) {
            values.add(value);
        }
        self.field("transformation", values);
    }

    public static Display.Brightness getBrightness(HostEntity self) {
        int packed = self.field(BRIGHTNESS) instanceof Number number ? number.intValue() : NONE;
        return packed == NONE ? null : new Display.Brightness(packed >> 4 & 15, packed >> 20 & 15);
    }

    public static void setBrightness(HostEntity self, Display.Brightness brightness) {
        self.field(BRIGHTNESS,
                brightness == null ? NONE : brightness.getBlockLight() << 4 | brightness.getSkyLight() << 20);
    }

    public static Color getGlowColorOverride(HostEntity self) {
        int color = self.field(GLOW) instanceof Number number ? number.intValue() : NONE;
        return color == NONE ? null : Color.fromARGB(color);
    }

    public static void setGlowColorOverride(HostEntity self, Color color) {
        self.field(GLOW, color == null ? NONE : color.asARGB());
    }

    public static final class OfText {
        private static final String STYLE = "Display$TextDisplay.DATA_STYLE_FLAGS_ID";
        private static final String TEXT = "Display$TextDisplay.DATA_TEXT_ID";
        private static final int LEFT_ALIGNED = 8;
        private static final int RIGHT_ALIGNED = 16;

        private OfText() {}

        private static int style(HostEntity self) {
            return self.field(STYLE) instanceof Number number ? number.intValue() : 0;
        }

        public static String getText(HostEntity self) {
            return Texts.toLegacy(((TextDisplay) self).text());
        }

        public static void setText(HostEntity self, String text) {
            self.field(TEXT, Texts.toNbt(text == null ? Component.empty() : Texts.fromLegacy(text)));
        }

        public static TextDisplay.TextAlignment getAlignment(HostEntity self) {
            int style = style(self);
            return (style & LEFT_ALIGNED) != 0 ? TextDisplay.TextAlignment.LEFT
                    : (style & RIGHT_ALIGNED) != 0 ? TextDisplay.TextAlignment.RIGHT : TextDisplay.TextAlignment.CENTER;
        }

        public static void setAlignment(HostEntity self, TextDisplay.TextAlignment alignment) {
            int others = style(self) & ~(LEFT_ALIGNED | RIGHT_ALIGNED);
            self.field(STYLE, (byte) (others | switch (alignment) {
                case LEFT -> LEFT_ALIGNED;
                case RIGHT -> RIGHT_ALIGNED;
                default -> 0;
            }));
        }
    }
}
