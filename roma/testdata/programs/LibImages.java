import java.awt.Color;
import java.awt.Graphics2D;
import java.awt.geom.AffineTransform;
import java.awt.image.BufferedImage;
import java.awt.image.ConvolveOp;
import java.awt.image.Kernel;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.security.SecureRandom;
import java.util.Iterator;
import java.util.Locale;
import java.util.TreeSet;
import javax.imageio.ImageIO;
import javax.imageio.ImageReader;
import javax.imageio.ImageWriter;

public class LibImages {
    static final int WIDTH = 9;
    static final int HEIGHT = 7;

    public static void main(String[] args) {
        System.setProperty("java.awt.headless", "true");
        headless();
        types();
        pixels();
        drawing();
        transforms();
        filters();
        codecs();
    }

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static void headless() {
        System.out.println("headless property: " + System.getProperty("java.awt.headless"));
        System.out.println("graphics environment: " + (java.awt.GraphicsEnvironment.isHeadless() ? "headless" : "screen"));
        System.out.println("toolkit: " + (java.awt.Toolkit.getDefaultToolkit() != null));
    }

    static void types() {
        int[] types = {BufferedImage.TYPE_INT_RGB, BufferedImage.TYPE_INT_ARGB, BufferedImage.TYPE_INT_ARGB_PRE,
            BufferedImage.TYPE_INT_BGR, BufferedImage.TYPE_3BYTE_BGR, BufferedImage.TYPE_4BYTE_ABGR,
            BufferedImage.TYPE_4BYTE_ABGR_PRE, BufferedImage.TYPE_BYTE_BINARY, BufferedImage.TYPE_BYTE_GRAY,
            BufferedImage.TYPE_BYTE_INDEXED, BufferedImage.TYPE_USHORT_565_RGB, BufferedImage.TYPE_USHORT_555_RGB,
            BufferedImage.TYPE_USHORT_GRAY};
        for (int type : types) {
            try {
                BufferedImage image = new BufferedImage(WIDTH, HEIGHT, type);
                System.out.println("type " + type + ": width " + image.getWidth() + " height " + image.getHeight()
                        + " bands " + image.getSampleModel().getNumBands() + " transfer " + image.getColorModel().getNumComponents()
                        + " alpha " + image.getColorModel().hasAlpha() + " transparent " + image.isAlphaPremultiplied());
            } catch (Exception e) {
                System.out.println("type " + type + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
        try {
            new BufferedImage(0, 3, BufferedImage.TYPE_INT_RGB);
            System.out.println("type zero: no exception");
        } catch (Exception e) {
            System.out.println("type zero: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            new BufferedImage(3, 3, -7);
            System.out.println("type odd: no exception");
        } catch (Exception e) {
            System.out.println("type odd: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }

    static BufferedImage filled(int type, int argb) {
        BufferedImage image = new BufferedImage(WIDTH, HEIGHT, type);
        int[] pixels = new int[WIDTH * HEIGHT];
        for (int at = 0; at < pixels.length; at++) {
            pixels[at] = argb;
        }
        image.setRGB(0, 0, WIDTH, HEIGHT, pixels, 0, WIDTH);
        return image;
    }

    static void pixels() {
        int[] values = {0x00000000, 0xFF000000, 0xFFFFFFFF, 0xFFFF0000, 0xFF00FF00, 0xFF0000FF, 0xFF123456, 0x7FFFFFFF};
        for (int type : new int[] {BufferedImage.TYPE_INT_RGB, BufferedImage.TYPE_INT_ARGB,
            BufferedImage.TYPE_4BYTE_ABGR, BufferedImage.TYPE_BYTE_GRAY}) {
            for (int value : values) {
                BufferedImage image = filled(type, value);
                int[] read = new int[WIDTH * HEIGHT];
                image.getRGB(0, 0, WIDTH, HEIGHT, read, 0, WIDTH);
                System.out.println("pixels " + type + " " + f("%08X", Integer.valueOf(value)) + ": first "
                        + f("%08X", Integer.valueOf(read[0])) + " same " + (read[0] == read[read.length - 1])
                        + " sum " + checksum(read) + " corner " + f("%08X", Integer.valueOf(image.getRGB(0, 0))));
            }
        }
        BufferedImage gray = filled(BufferedImage.TYPE_BYTE_GRAY, 0xFF808080);
        System.out.println("gray model: " + gray.getSampleModel().getNumBands() + " bands "
                + gray.getRaster().getNumBands() + " width " + gray.getRaster().getWidth()
                + " raster " + gray.getRaster().getClass().getSimpleName());
        System.out.println("gray samples: " + gray.getRaster().getSample(2, 2, 0) + " "
                + gray.getRaster().getPixel(3, 3, new int[1])[0] + " " + (gray.getRaster().getNumDataElements() > 0));
        BufferedImage sub = gray.getSubimage(1, 1, 3, 3);
        System.out.println("sub image: " + sub.getWidth() + "x" + sub.getHeight() + " shared " + (sub.getRGB(0, 0) == gray.getRGB(1, 1)));
        BufferedImage copy = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_ARGB);
        copy.getGraphics().drawImage(filled(BufferedImage.TYPE_3BYTE_BGR, 0xFF808080), 0, 0, null);
        System.out.println("copied: " + f("%08X", Integer.valueOf(copy.getRGB(0, 0))) + " " + (copy.getWidth() == WIDTH));
    }

    static int checksum(int[] pixels) {
        int total = 0;
        for (int pixel : pixels) {
            total = total * 31 + (pixel >>> 8);
        }
        return total;
    }

    static void drawing() {
        BufferedImage image = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_ARGB);
        Graphics2D graphics = image.createGraphics();
        try {
            System.out.println("graphics: " + (graphics != null) + " transform " + graphics.getTransform()
                    + " color " + graphics.getColor() + " hints " + graphics.getRenderingHints().size());
            graphics.setColor(Color.RED);
            graphics.fillRect(1, 1, 3, 2);
            graphics.setColor(new Color(0, 128, 255, 64));
            graphics.drawLine(0, 0, WIDTH - 1, HEIGHT - 1);
            graphics.setColor(Color.WHITE);
            graphics.fillRect(WIDTH - 2, HEIGHT - 2, 2, 2);
            System.out.println("drawn: " + f("%08X", Integer.valueOf(image.getRGB(2, 2))) + " "
                    + f("%08X", Integer.valueOf(image.getRGB(0, 0))) + " " + f("%08X", Integer.valueOf(image.getRGB(8, 6))));
            BufferedImage scaled = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_RGB);
            BufferedImage source = filled(BufferedImage.TYPE_INT_ARGB, 0xFF00FF00);
            Graphics2D scaledGraphics = scaled.createGraphics();
            try {
                scaledGraphics.drawImage(source, 0, 0, WIDTH, HEIGHT, 0, 0, WIDTH, HEIGHT, null);
                System.out.println("scaled: " + f("%08X", Integer.valueOf(scaled.getRGB(4, 3))) + " "
                        + (scaledGraphics.getTransform().getScaleX() == 1.0));
            } finally {
                scaledGraphics.dispose();
            }
            BufferedImage flipped = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_RGB);
            Graphics2D flip = flipped.createGraphics();
            try {
                flip.rotate(Math.PI, WIDTH / 2.0, HEIGHT / 2.0);
                flip.drawImage(source, 0, 0, null);
                System.out.println("rotated: " + f("%08X", Integer.valueOf(flipped.getRGB(0, 0))));
            } finally {
                flip.dispose();
            }
        } finally {
            graphics.dispose();
        }
        for (Color color : new Color[] {Color.RED, Color.GREEN, Color.BLUE, Color.WHITE, Color.BLACK, new Color(1, 2, 3, 4)}) {
            BufferedImage painted = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_ARGB);
            Graphics2D paint = painted.createGraphics();
            paint.setColor(color);
            paint.fillRect(0, 0, WIDTH, HEIGHT);
            paint.drawLine(0, 0, WIDTH - 1, 0);
            paint.dispose();
            System.out.println("fill " + color.getRGB() + ": " + f("%08X", Integer.valueOf(painted.getRGB(4, 3)))
                    + " alpha " + color.getAlpha() + " red " + color.getRed() + " green " + color.getGreen()
                    + " blue " + color.getBlue());
        }
        BufferedImage region = filled(BufferedImage.TYPE_INT_ARGB, 0xFF010203);
        int[] partial = new int[2 * 2];
        region.getRGB(3, 2, 2, 2, partial, 0, 4);
        region.setRGB(3, 2, 1, 1, new int[] {0xFF040302}, 0, 1);
        System.out.println("region: " + partial.length + " " + f("%08X", Integer.valueOf(partial[0]))
                + " " + f("%08X", Integer.valueOf(region.getRGB(3, 2))) + " " + f("%08X", Integer.valueOf(region.getRGB(4, 2))));
        BufferedImage second = new BufferedImage(2, 2, BufferedImage.TYPE_INT_ARGB);
        Graphics2D small = second.createGraphics();
        try {
            small.drawImage(image, 0, 0, 2, 2, null);
            System.out.println("downscaled: " + f("%08X", Integer.valueOf(second.getRGB(1, 1))));
        } finally {
            small.dispose();
        }
    }

    static void transforms() {
        AffineTransform identity = new AffineTransform();
        System.out.println("identity: " + identity.isIdentity() + " " + identity.getScaleX() + " " + identity.getTranslateX());
        AffineTransform scale = AffineTransform.getScaleInstance(2.5, 0.5);
        AffineTransform translate = AffineTransform.getTranslateInstance(3.0, -2.0);
        AffineTransform rotate = AffineTransform.getRotateInstance(Math.PI / 2.0);
        AffineTransform combined = new AffineTransform(scale);
        combined.concatenate(translate);
        System.out.println("combined: " + combined.getScaleX() + " " + combined.getScaleY() + " "
                + combined.getTranslateX() + " " + combined.getTranslateY());
        System.out.println("rotate: " + f("%.6f", Double.valueOf(rotate.getScaleX())) + " "
                + f("%.6f", Double.valueOf(rotate.getScaleY())));
        try {
            System.out.println("inverse: " + translate.createInverse().getTranslateX() + " " + combined.isIdentity());
        } catch (java.awt.geom.NoninvertibleTransformException e) {
            System.out.println("inverse: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        java.awt.geom.Point2D.Double point = new java.awt.geom.Point2D.Double(2.0, 3.0);
        System.out.println("map: " + f("%.3f", Double.valueOf(identity.transform(point, null).getX())) + " "
                + f("%.3f", Double.valueOf(scale.transform(point, null).getY()))
                + " " + (combined.equals(scale) ? "same" : "different"));
        System.out.println("type: " + identity.getType() + " " + AffineTransform.TYPE_GENERAL_TRANSFORM
                + " " + AffineTransform.getQuadrantRotateInstance(2).isIdentity());
        try {
            AffineTransform.getTranslateInstance(1.0, 2.0).createInverse().preConcatenate(identity);
            System.out.println("concatenate: no exception");
        } catch (Exception e) {
            System.out.println("concatenate: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }

    static void filters() {
        try {
            float[] blur = {1.0f / 9.0f, 1.0f / 9.0f, 1.0f / 9.0f, 1.0f / 9.0f, 1.0f / 9.0f, 1.0f / 9.0f,
                1.0f / 9.0f, 1.0f / 9.0f, 1.0f / 9.0f};
            ConvolveOp op = new ConvolveOp(new Kernel(3, 3, blur), ConvolveOp.EDGE_NO_OP, null);
            BufferedImage source = filled(BufferedImage.TYPE_INT_ARGB, 0xFF336699);
            BufferedImage result = op.filter(source, null);
            int[] read = new int[WIDTH * HEIGHT];
            result.getRGB(0, 0, WIDTH, HEIGHT, read, 0, WIDTH);
            System.out.println("convolve: " + result.getType() + " " + f("%08X", Integer.valueOf(read[0]))
                    + " sum " + checksum(read) + " source " + (result == source ? "same" : "new"));
            System.out.println("convolve wrap: " + f("%08X", Integer.valueOf(op.filter(source, new BufferedImage(WIDTH, HEIGHT, source.getType())).getRGB(0, 0))));
        } catch (Exception e) {
            System.out.println("convolve: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            Kernel kernel = new Kernel(2, 2, new float[] {0.5f, 0.5f, 0.5f, 0.5f});
            System.out.println("kernel: " + kernel.getWidth() + "x" + kernel.getHeight() + " "
                    + (kernel instanceof java.awt.image.Kernel) + " filtered "
                    + new ConvolveOp(kernel, ConvolveOp.EDGE_ZERO_FILL, null).filter(new BufferedImage(2, 2, BufferedImage.TYPE_INT_RGB), null).getType());
        } catch (Exception e) {
            System.out.println("kernel: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            new ConvolveOp(new Kernel(0, 1, new float[0]), ConvolveOp.EDGE_ZERO_FILL, null);
            System.out.println("kernel zero: no exception");
        } catch (Exception e) {
            System.out.println("kernel zero: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }

    static void codecs() {
        TreeSet<String> readers = new TreeSet<String>();
        TreeSet<String> writers = new TreeSet<String>();
        try {
            for (Iterator<ImageReader> each = ImageIO.getImageReadersByFormatName("png"); each.hasNext(); ) {
                readers.add(each.next().getFormatName());
            }
        } catch (java.io.IOException e) {
            System.out.println("readers: " + e.getClass().getSimpleName());
        }
        for (Iterator<ImageWriter> each = ImageIO.getImageWritersByFormatName("bmp"); each.hasNext(); ) {
            writers.add(each.next().getClass().getSimpleName());
        }
        System.out.println("codecs: readers " + readers + " writers " + writers);
        System.out.println("mime: " + ImageIO.getReaderMIMETypes().length + " " + ImageIO.getWriterMIMETypes().length
                + " " + ImageIO.getReaderFormatNames().length + " " + ImageIO.getWriterFormatNames().length);
        for (String format : new String[] {"png", "bmp", "jpg", "gif"}) {
            try {
                BufferedImage image = filled(BufferedImage.TYPE_INT_ARGB, 0xFF204060);
                ByteArrayOutputStream out = new ByteArrayOutputStream();
                ImageIO.write(image, format, out);
                byte[] bytes = out.toByteArray();
                BufferedImage back = ImageIO.read(new ByteArrayInputStream(bytes));
                System.out.println("codec " + format + ": bytes " + bytes.length + " read "
                        + (back == null ? "none" : back.getWidth() + "x" + back.getHeight() + " type " + back.getType())
                        + " pixel " + (back == null ? "none" : f("%08X", Integer.valueOf(back.getRGB(0, 0))))
                        + " same " + (back != null && back.getRGB(0, 0) == image.getRGB(0, 0)));
            } catch (Exception e) {
                System.out.println("codec " + format + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
        try {
            BufferedImage back = ImageIO.read(new ByteArrayInputStream(new byte[] {1, 2, 3}));
            System.out.println("codec empty: " + back);
        } catch (Exception e) {
            System.out.println("codec empty: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("codec missing: " + ImageIO.write(filled(BufferedImage.TYPE_INT_RGB, 0xFF000000), "xyz", new ByteArrayOutputStream()));
        } catch (Exception e) {
            System.out.println("codec missing: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }
}