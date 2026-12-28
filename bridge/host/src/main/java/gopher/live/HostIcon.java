package gopher.live;

import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Base64;
import javax.imageio.ImageIO;
import org.bukkit.util.CachedServerIcon;

/** The picture beside a server in the list, as clients want it. */
public final class HostIcon implements CachedServerIcon {
    private static final String START = "data:image/png;base64,";
    private static final int SIDE = 64;

    private final String data;

    private HostIcon(byte[] png) {
        data = START + Base64.getEncoder().encodeToString(png);
    }

    /** Null for no picture. */
    public static CachedServerIcon of(byte[] png) {
        return png == null || png.length == 0 ? null : new HostIcon(png);
    }

    static CachedServerIcon of(BufferedImage image) throws IOException {
        if (image == null || image.getWidth() != SIDE || image.getHeight() != SIDE) {
            throw new IllegalArgumentException("the icon of a server is a picture of 64 by 64 pixels");
        }
        ByteArrayOutputStream png = new ByteArrayOutputStream();
        ImageIO.write(image, "PNG", png);
        return new HostIcon(png.toByteArray());
    }

    static CachedServerIcon read(Path file) throws IOException {
        byte[] png = Files.readAllBytes(file);
        of(ImageIO.read(new ByteArrayInputStream(png)));
        return new HostIcon(png);
    }

    public static byte[] bytesOf(CachedServerIcon icon) {
        String text = icon == null ? null : icon.getData();
        return text == null || !text.startsWith(START) ? new byte[0] : Base64.getDecoder().decode(text.substring(START.length()));
    }

    @Override
    public String getData() {
        return data;
    }
}
