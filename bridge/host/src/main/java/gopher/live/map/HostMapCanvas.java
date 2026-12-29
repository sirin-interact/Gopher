package gopher.live.map;

import java.awt.Color;
import java.awt.Image;
import java.util.Arrays;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapCursorCollection;
import org.bukkit.map.MapFont;
import org.bukkit.map.MapPalette;
import org.bukkit.map.MapView;

/** What one renderer has drawn. */
public abstract class HostMapCanvas implements MapCanvas {
    static final String CLASS = "org.bukkit.craftbukkit.map.CraftMapCanvas";
    static final int SIDE = 128;
    /** Stands for a pixel that nobody has drawn. The numbers from here down to -8 are no colours. */
    private static final byte UNTOUCHED = -1;
    private static final byte LAST_COLOR = -9;
    private static final char COLOR = '\u00A7';

    private final byte[] pixels = new byte[SIDE * SIDE];
    private MapCursorCollection cursors = new MapCursorCollection();
    private HostMapView view;
    private byte[] base;
    private boolean blank = true;

    void begin(HostMapView view) {
        this.view = view;
        Arrays.fill(pixels, UNTOUCHED);
    }

    /** Shows the renderer what those before it have drawn. */
    void base(byte[] base) {
        this.base = base;
    }

    boolean isBlank() {
        return blank;
    }

    void fill(byte[] all) {
        System.arraycopy(all, 0, pixels, 0, pixels.length);
        blank = false;
    }

    void drawOn(byte[] picture) {
        if (blank) {
            return;
        }
        for (int i = 0; i < pixels.length; i++) {
            if (pixels[i] >= 0 || pixels[i] <= LAST_COLOR) {
                picture[i] = pixels[i];
            }
        }
    }

    private static boolean isInside(int x, int y) {
        return x >= 0 && y >= 0 && x < SIDE && y < SIDE;
    }

    @Override
    public MapView getMapView() {
        return view;
    }

    @Override
    public MapCursorCollection getCursors() {
        return cursors;
    }

    @Override
    public void setCursors(MapCursorCollection cursors) {
        this.cursors = cursors;
    }

    @Override
    @SuppressWarnings("removal")
    public void setPixelColor(int x, int y, Color color) {
        setPixel(x, y, color == null ? UNTOUCHED : MapPalette.matchColor(color));
    }

    @Override
    @SuppressWarnings("removal")
    public Color getPixelColor(int x, int y) {
        byte pixel = getPixel(x, y);
        return pixel == UNTOUCHED ? null : MapPalette.getColor(pixel);
    }

    @Override
    @SuppressWarnings("removal")
    public Color getBasePixelColor(int x, int y) {
        return MapPalette.getColor(getBasePixel(x, y));
    }

    @Override
    public void setPixel(int x, int y, byte color) {
        if (isInside(x, y)) {
            pixels[y * SIDE + x] = color;
            blank = false;
        }
    }

    @Override
    public byte getPixel(int x, int y) {
        return isInside(x, y) ? pixels[y * SIDE + x] : 0;
    }

    @Override
    public byte getBasePixel(int x, int y) {
        return isInside(x, y) && base != null ? base[y * SIDE + x] : 0;
    }

    @Override
    @SuppressWarnings("removal")
    public void drawImage(int x, int y, Image image) {
        int width = image.getWidth(null);
        int height = image.getHeight(null);
        byte[] colors = MapPalette.imageToBytes(image);
        for (int row = Math.max(0, -y); row < Math.min(height, SIDE - y); row++) {
            int from = Math.max(0, -x);
            int length = Math.min(width, SIDE - x) - from;
            if (length > 0) {
                System.arraycopy(colors, row * width + from, pixels, (y + row) * SIDE + x + from, length);
                blank = false;
            }
        }
    }

    /** A colour is written as its number between a section sign and a semicolon. */
    @Override
    @SuppressWarnings("removal")
    public void drawText(int x, int y, MapFont font, String text) {
        if (!font.isValid(text)) {
            throw new IllegalArgumentException("text contains invalid characters");
        }
        int column = x;
        int row = y;
        byte color = MapPalette.DARK_GRAY;
        for (int i = 0; i < text.length(); i++) {
            char symbol = text.charAt(i);
            if (symbol == '\n') {
                column = x;
                row += font.getHeight() + 1;
                continue;
            }
            int end = symbol == COLOR ? text.indexOf(';', i) : -1;
            if (end >= 0) {
                try {
                    color = Byte.parseByte(text.substring(i + 1, end));
                    i = end;
                    continue;
                } catch (NumberFormatException e) {
                    throw new IllegalArgumentException("Text contains unterminated color string", e);
                }
            }
            MapFont.CharacterSprite sprite = font.getChar(symbol);
            for (int down = 0; down < font.getHeight(); down++) {
                for (int right = 0; right < sprite.getWidth(); right++) {
                    if (sprite.get(down, right)) {
                        setPixel(column + right, row + down, color);
                    }
                }
            }
            column += sprite.getWidth() + 1;
        }
    }
}
