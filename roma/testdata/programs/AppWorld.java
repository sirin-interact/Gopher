import java.util.Arrays;
import java.util.Locale;

public class AppWorld {

    static final int VOL = 16 * 16 * 16;

    static final int AIR = 0;
    static final int STONE = 1;
    static final int WATER = 2;
    static final int LAMP = 3;
    static final int WOOD = 4;
    static final int LEAF = 5;
    static final int ORE = 6;
    static final int GLASS = 7;

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static long mix(long x, long y, long seed) {
        long z = x * 0x9E3779B97F4A7C15L + y * 0xC2B2AE3D27D4EB4FL + seed * 0x165667B19E3779B9L;
        z = (z ^ (z >>> 30)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 27)) * 0x94D049BB133111EBL;
        return z ^ (z >>> 31);
    }

    static long hashBytes(byte[] a) {
        long h = 0xCBF29CE484222325L;
        for (int i = 0; i < a.length; i++) {
            h = (h ^ (a[i] & 0xFFL)) * 0x100000001B3L;
        }
        return h;
    }

    // Direct storage: four bits per cell, sixteen cells per word, low bits
    // first, so cell 15 and cell 16 live in different words.
    static final class AppWorldBits {
        final long[] data = new long[VOL / 16];

        void set(int i, int v) {
            int w = i >>> 4;
            int s = (i & 15) * 4;
            data[w] &= ~(15L << s);
            data[w] |= ((long) v & 0xF) << s;
        }

        int get(int i) {
            return (int) ((data[i >>> 4] >>> ((i & 15) * 4)) & 0xF);
        }

        long checksum() {
            long h = 0xCBF29CE484222325L;
            for (long word : data) {
                h = (h ^ word) * 0x100000001B3L;
            }
            return h;
        }
    }

    static long readBits(long[] d, int pos, int bits) {
        int w = pos >>> 6;
        int s = pos & 63;
        long mask = (bits >= 64) ? -1L : (1L << bits) - 1;
        if (s + bits <= 64) {
            return (d[w] >>> s) & mask;
        }
        return ((d[w] >>> s) | (d[w + 1] << (64 - s))) & mask;
    }

    static void writeBits(long[] d, int pos, int bits, long val) {
        int w = pos >>> 6;
        int s = pos & 63;
        if (s + bits <= 64) {
            long mask = ((1L << bits) - 1) << s;
            d[w] &= ~mask;
            d[w] |= (val & ((1L << bits) - 1)) << s;
            return;
        }
        int first = 64 - s;
        d[w] &= ~(((1L << first) - 1) << s);
        d[w] |= (val & ((1L << first) - 1)) << s;
        int second = bits - first;
        d[w + 1] &= ~((1L << second) - 1);
        d[w + 1] |= (val >>> first) & ((1L << second) - 1);
    }

    // Packed palette: block ids live in a table and every cell stores only a
    // palette index, with the width of the index growing when the table does.
    static final class AppWorldPalette {
        final int[] palette = new int[64];
        int size;
        int bits = 4;
        long[] data = new long[(VOL * bits + 63) / 64];
        final int[] index = new int[VOL];

        int indexOf(int block) {
            for (int k = 0; k < size; k++) {
                if (palette[k] == block) {
                    return k;
                }
            }
            return -1;
        }

        void set(int i, int block) {
            int idx = indexOf(block);
            if (idx < 0) {
                if (size == (1 << bits)) {
                    bits++;
                    data = new long[(VOL * bits + 63) / 64];
                }
                if (size == palette.length) {
                    throw new IllegalStateException("palette is full");
                }
                palette[size] = block;
                idx = size;
                size++;
            }
            writeBits(data, i * bits, bits, idx);
            index[i] = idx;
        }

        int get(int i) {
            return palette[(int) readBits(data, i * bits, bits)];
        }

        long dataChecksum() {
            long h = 0xCBF29CE484222325L;
            for (long word : data) {
                h = (h ^ word) * 0x100000001B3L;
            }
            for (int k = 0; k < size; k++) {
                h = (h ^ palette[k]) * 0x100000001B3L;
            }
            return h;
        }
    }

    static final class AppWorldNoise {
        static double lattice(int x, int z, long seed) {
            long h = mix(x, z, seed);
            return ((h >>> 11) & 0x1FFFFFFFFFFFFFL) * (1.0 / 9007199254740992.0);
        }

        static double smooth(double t) {
            return t * t * (3.0 - 2.0 * t);
        }

        static double noise2(double x, double z, long seed) {
            int x0 = (int) StrictMath.floor(x);
            int z0 = (int) StrictMath.floor(z);
            double fx = smooth(x - x0);
            double fz = smooth(z - z0);
            double a = lattice(x0, z0, seed);
            double b = lattice(x0 + 1, z0, seed);
            double c = lattice(x0, z0 + 1, seed);
            double d = lattice(x0 + 1, z0 + 1, seed);
            double ab = a + (b - a) * fx;
            double cd = c + (d - c) * fx;
            return ab + (cd - ab) * fz;
        }

        static int surfaceY(int wx, int wz, long seed) {
            double n = noise2(wx * 0.05, wz * 0.05, seed);
            return 4 + (int) StrictMath.floor(n * 10);
        }
    }

    // Light spreads from lamps through open cells. Each neighbour costs one
    // level, water costs three, and solid blocks are not lit at all.
    static final class AppWorldLight {
        static int cost(int block) {
            if (block == AIR || block == GLASS || block == LEAF) {
                return 1;
            }
            if (block == WATER) {
                return 3;
            }
            return -1;
        }

        static byte[] spread(byte[] blocks) {
            byte[] level = new byte[VOL];
            // A cell can improve several times, so the queue holds more
            // slots than the chunk has cells.
            int[] queue = new int[VOL * 16];
            int head = 0;
            int tail = 0;
            for (int i = 0; i < VOL; i++) {
                if (blocks[i] == LAMP) {
                    level[i] = 15;
                    queue[tail++] = i;
                }
            }
            while (head < tail) {
                int node = queue[head++];
                int x = node & 15;
                int y = (node >>> 4) & 15;
                int z = node >>> 8;
                int lvl = level[node];
                for (int d = 0; d < 6; d++) {
                    int nx = x + (d == 0 ? 1 : d == 1 ? -1 : 0);
                    int ny = y + (d == 2 ? 1 : d == 3 ? -1 : 0);
                    int nz = z + (d == 4 ? 1 : d == 5 ? -1 : 0);
                    if (nx < 0 || ny < 0 || nz < 0 || nx > 15 || ny > 15 || nz > 15) {
                        continue;
                    }
                    int ni = (nz << 8) | (ny << 4) | nx;
                    int c = cost(blocks[ni]);
                    if (c < 0) {
                        continue;
                    }
                    int nl = lvl - c;
                    if (nl > level[ni] && tail < queue.length) {
                        level[ni] = (byte) nl;
                        queue[tail++] = ni;
                    }
                }
            }
            return level;
        }

        static long checksum(byte[] level) {
            long h = 0xCBF29CE484222325L;
            for (byte b : level) {
                h = (h ^ b) * 0x100000001B3L;
            }
            return h;
        }
    }

    static int index(int x, int y, int z) {
        return (z << 8) | (y << 4) | x;
    }

    // Fills one chunk into paletted storage and returns the same data as a
    // plain byte array in scan order.
    static byte[] generate(int cx, int cz, long seed, AppWorldPalette palette) {
        byte[] out = new byte[VOL];
        for (int z = 0; z < 16; z++) {
            for (int x = 0; x < 16; x++) {
                int wx = cx * 16 + x;
                int wz = cz * 16 + z;
                int h = AppWorldNoise.surfaceY(wx, wz, seed);
                for (int y = 0; y < 16; y++) {
                    int block;
                    if (y < h - 2) {
                        block = STONE;
                    } else if (y < h) {
                        block = ORE;
                    } else if (y == h) {
                        block = mix(wx, wz, seed) % 7 == 0 ? LAMP : WOOD;
                    } else if (y == h + 1 && mix(wx, wz + 3, seed) % 11 == 0) {
                        block = LEAF;
                    } else if (y <= 7) {
                        block = WATER;
                    } else {
                        block = AIR;
                    }
                    int i = index(x, y, z);
                    palette.set(i, block);
                    out[i] = (byte) block;
                }
            }
        }
        return out;
    }

    // Highest lit-free block of a column plus one, or zero for a bare column.
    static int heightAt(byte[] blocks, int x, int z) {
        for (int y = 15; y >= 0; y--) {
            int b = blocks[index(x, y, z)] & 0xFF;
            if (b != AIR && b != WATER) {
                return y + 1;
            }
        }
        return 0;
    }

    public static void main(String[] args) {
        long seed = 20270102L;

        AppWorldBits bits = new AppWorldBits();
        for (int i = 0; i < VOL; i++) {
            bits.set(i, i % 16);
        }
        System.out.println("bits.first: " + bits.get(0));
        System.out.println("bits.wordEnd: " + bits.get(15));
        System.out.println("bits.wordStart: " + bits.get(16));
        System.out.println("bits.last: " + bits.get(VOL - 1));
        System.out.println("bits.checksum: " + bits.checksum());
        for (int i = 0; i < VOL; i++) {
            bits.set(i, 15);
        }
        System.out.println("bits.fullChecksum: " + bits.checksum());
        bits.set(VOL - 1, 0);
        System.out.println("bits.edgeGet: " + bits.get(VOL - 1) + " " + bits.get(VOL - 2));

        AppWorldPalette pal = new AppWorldPalette();
        for (int i = 0; i < VOL; i++) {
            pal.set(i, i % 20);
        }
        int mismatches = 0;
        for (int i = 0; i < VOL; i++) {
            if (pal.get(i) != i % 20) {
                mismatches++;
            }
        }
        System.out.println("pal.kinds: " + pal.size);
        System.out.println("pal.bits: " + pal.bits);
        System.out.println("pal.mismatches: " + mismatches);
        System.out.println("pal.checksum: " + pal.dataChecksum());
        for (int i = 0; i < VOL; i++) {
            pal.set(i, i % 3);
        }
        System.out.println("pal.overwriteBits: " + pal.bits);
        System.out.println("pal.overwriteChecksum: " + pal.dataChecksum());

        AppWorldPalette full = new AppWorldPalette();
        for (int k = 0; k < 64; k++) {
            full.set(0, k + 100);
        }
        System.out.println("pal.fullSize: " + full.size);
        System.out.println("pal.fullBits: " + full.bits);
        try {
            full.set(1, 999);
            System.out.println("pal.fullAdd: none");
        } catch (IllegalStateException e) {
            System.out.println("pal.fullAdd.class: " + e.getClass().getSimpleName());
            System.out.println("pal.fullAdd.message: " + e.getMessage());
        }

        AppWorldPalette[] palettes = new AppWorldPalette[64];
        byte[][] chunks = new byte[64][];
        for (int cz = 0; cz < 8; cz++) {
            for (int cx = 0; cx < 8; cx++) {
                int slot = cz * 8 + cx;
                palettes[slot] = new AppWorldPalette();
                chunks[slot] = generate(cx, cz, seed, palettes[slot]);
            }
        }
        long regionHash = 0;
        long litTotal = 0;
        for (int slot = 0; slot < 64; slot++) {
            byte[] blocks = chunks[slot];
            AppWorldPalette palette = palettes[slot];
            for (int i = 0; i < VOL; i++) {
                if (palette.get(i) != (blocks[i] & 0xFF)) {
                    mismatches++;
                }
            }
            long chunkHash = hashBytes(blocks);
            regionHash = regionHash * 0x100000001B3L + chunkHash;
            byte[] light = AppWorldLight.spread(blocks);
            long lit = 0;
            for (int i = 0; i < VOL; i++) {
                if (light[i] > 0) {
                    lit++;
                }
            }
            litTotal += lit;
            int cx = slot % 8;
            int cz = slot / 8;
            System.out.println(f("chunk.%d.%d.hash: %d", cx, cz, chunkHash));
            System.out.println(f("chunk.%d.%d.lit: %d", cx, cz, lit));
        }
        System.out.println("region.hash: " + regionHash);
        System.out.println("region.mismatches: " + mismatches);
        System.out.println("region.litTotal: " + litTotal);

        byte[] focus = chunks[3 * 8 + 4];
        for (int k = 0; k < 16; k++) {
            System.out.println(f("height.%d: %d", k, heightAt(focus, k, k)));
        }
        long heightHash = 0;
        for (int z = 0; z < 16; z++) {
            for (int x = 0; x < 16; x++) {
                heightHash = heightHash * 31 + heightAt(focus, x, z);
            }
        }
        System.out.println("height.hash: " + heightHash);

        int[] kindCount = new int[8];
        for (int i = 0; i < VOL; i++) {
            kindCount[focus[i] & 0xFF]++;
        }
        for (int kind = 0; kind < 8; kind++) {
            System.out.println(f("kinds.%d: %d", kind, kindCount[kind]));
        }
        byte[] focusLight = AppWorldLight.spread(focus);
        for (int k = 0; k < 16; k++) {
            System.out.println(f("light.%d: %d", k, focusLight[index(k, 15, k)] & 0xFF));
        }
        System.out.println("light.checksum: " + AppWorldLight.checksum(focusLight));

        for (double x : new double[] { 0.0, -3.5, 12.25, 100.0 }) {
            for (double z : new double[] { 0.0, 7.75, -20.5 }) {
                System.out.println(f("noise.%s.%s: %.6f", x, z, AppWorldNoise.noise2(x, z, seed)));
            }
        }
        for (long s = 1; s <= 8; s++) {
            System.out.println(f("noise.seed%d: %.6f", s, AppWorldNoise.noise2(3.5, -2.25, s * 1000)));
        }

        byte[] empty = new byte[VOL];
        byte[] emptyLight = AppWorldLight.spread(empty);
        long emptySum = 0;
        for (byte b : emptyLight) {
            emptySum += b;
        }
        System.out.println("light.emptySum: " + emptySum);
        System.out.println("light.emptyChecksum: " + AppWorldLight.checksum(emptyLight));
        byte[] corner = new byte[VOL];
        corner[index(0, 0, 0)] = LAMP;
        byte[] cornerLight = AppWorldLight.spread(corner);
        System.out.println("light.corner: " + (cornerLight[index(0, 0, 0)] & 0xFF));
        System.out.println("light.cornerDiag: " + (cornerLight[index(1, 1, 1)] & 0xFF));
        System.out.println("height.empty: " + heightAt(empty, 5, 5));
        System.out.println("height.waterOnly: " + heightAt(onlyWater(), 9, 9));

        AppWorldPalette re = new AppWorldPalette();
        byte[] again = generate(4, 3, seed, re);
        System.out.println("replay.same: " + (hashBytes(again) == hashBytes(chunks[3 * 8 + 4])));
        System.out.println("summary.done: 1");
    }

    static byte[] onlyWater() {
        byte[] b = new byte[VOL];
        Arrays.fill(b, (byte) WATER);
        return b;
    }
}