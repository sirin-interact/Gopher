package gopher.value.block;

import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.gen.AddedBlock;
import gopher.gen.AddedState;
import gopher.value.Columns;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Locale;
import org.bukkit.Color;
import org.bukkit.util.BoundingBox;

/** What the version pack knows about every single block state. */
public final class StateTable {
    /** What is either true or false for a state, under the name it has in the version pack. */
    public enum Flag {
        REPLACEABLE, SOLID, REQUIRES_TOOL, RANDOM_TICKS, IGNITED_BY_LAVA, REDSTONE_CONDUCTOR
    }

    private static final int SUPPORT_KINDS = 3;

    private final Pack pack;
    private final int[] flags;
    private final double[] hardness;
    private final byte[] light;
    private final byte[] push;
    private final byte[] mapColor;
    private final int[] mapColors;
    private final byte[] instrument;
    private final int[] sturdy;
    private final char[] sound;
    private final char[] collision;
    private final byte[] heightmaps;
    private final char[] clockwise;
    private final char[] mirroredLeftRight;
    private final char[] mirroredFrontBack;
    private final int[] masks = new int[Flag.values().length];
    private volatile List<List<BoundingBox>> shapes;
    private volatile Sounds sounds;

    private record Sounds(double[] volume, double[] pitch, int[][] events) {}

    StateTable(Pack pack, int count) {
        this.pack = pack;
        Columns states = new Columns(pack.tables().table("state"), count);
        flags = states.ints("flags");
        hardness = states.doubles("destroy_speed");
        light = bytes(states.ints("light"));
        push = bytes(states.ints("push"));
        mapColor = bytes(states.ints("map_color"));
        mapColors = new Columns(pack.tables().table("map_color")).ints("rgb");
        instrument = bytes(states.ints("instrument"));
        sturdy = states.ints("sturdy");
        sound = chars(states.ints("sound"));
        collision = chars(states.ints("collision"));
        heightmaps = bytes(states.ints("heightmaps"));
        clockwise = chars(states.ints("rotate_cw90"));
        mirroredLeftRight = chars(states.ints("mirror_lr"));
        mirroredFrontBack = chars(states.ints("mirror_fb"));
        PackTables.Table names = pack.tables().table("state_flag");
        List<String> known = names.rows() == 0 ? List.of() : List.of(names.strings("name"));
        for (Flag flag : Flag.values()) {
            int bit = known.indexOf(flag.name().toLowerCase(Locale.ROOT));
            masks[flag.ordinal()] = bit < 0 ? 0 : 1 << bit;
        }
    }

    /** Expand once at bootstrap. Ordinary reads keep the same flat array accesses. */
    StateTable(StateTable base, int count) {
        pack = base.pack;
        mapColors = base.mapColors;
        shapes = base.shapes;
        sounds = base.sounds;
        System.arraycopy(base.masks, 0, masks, 0, masks.length);
        flags = Arrays.copyOf(base.flags, count);
        hardness = Arrays.copyOf(base.hardness, count);
        light = Arrays.copyOf(base.light, count);
        push = Arrays.copyOf(base.push, count);
        mapColor = Arrays.copyOf(base.mapColor, count);
        instrument = Arrays.copyOf(base.instrument, count);
        sturdy = Arrays.copyOf(base.sturdy, count);
        sound = Arrays.copyOf(base.sound, count);
        collision = Arrays.copyOf(base.collision, count);
        heightmaps = Arrays.copyOf(base.heightmaps, count);
        clockwise = Arrays.copyOf(base.clockwise, count);
        mirroredLeftRight = Arrays.copyOf(base.mirroredLeftRight, count);
        mirroredFrontBack = Arrays.copyOf(base.mirroredFrontBack, count);
    }

    void add(AddedBlock block, int vanilla) {
        int id = block.first();
        for (AddedState state : block.states()) {
            int from = state.display();
            if (from < 0 || from >= vanilla || !Float.isFinite(state.hardness()) || state.light() < 0 || state.light() > 15) {
                throw new IllegalArgumentException("Invalid state " + id + " of " + block.name());
            }
            flags[id] = flags[from] & ~masks[Flag.RANDOM_TICKS.ordinal()];
            hardness[id] = state.hardness();
            light[id] = (byte) state.light();
            push[id] = push[from];
            mapColor[id] = mapColor[from];
            instrument[id] = instrument[from];
            sturdy[id] = sturdy[from];
            sound[id] = sound[from];
            collision[id] = collision[from];
            heightmaps[id] = heightmaps[from];
            clockwise[id] = mirroredLeftRight[id] = mirroredFrontBack[id] = (char) id;
            id++;
        }
    }

    private static byte[] bytes(int[] values) {
        byte[] result = new byte[values.length];
        for (int i = 0; i < values.length; i++) {
            result[i] = (byte) values[i];
        }
        return result;
    }

    private static char[] chars(int[] values) {
        char[] result = new char[values.length];
        for (int i = 0; i < values.length; i++) {
            result[i] = (char) values[i];
        }
        return result;
    }

    public boolean has(int state, Flag flag) {
        return (flags[state] & masks[flag.ordinal()]) != 0;
    }

    public int count() {
        return flags.length;
    }

    /** Whether the map of heights with this number of the game ends at such a block. */
    public boolean counts(int state, int heightmap) {
        return (heightmaps[state] >> heightmap & 1) != 0;
    }

    public float hardness(int state) {
        return (float) hardness[state];
    }

    int light(int state) {
        return light[state];
    }

    int push(int state) {
        return push[state];
    }

    public int instrument(int state) {
        return instrument[state];
    }

    /** The face counts down, up, north, south, west, east; the support full, center, rigid. */
    boolean isSturdy(int state, int face, int support) {
        return (sturdy[state] >> face * SUPPORT_KINDS + support & 1) != 0;
    }

    int rotatedClockwise(int state) {
        return clockwise[state];
    }

    int mirroredLeftRight(int state) {
        return mirroredLeftRight[state];
    }

    int mirroredFrontBack(int state) {
        return mirroredFrontBack[state];
    }

    Color mapColor(int state) {
        return Color.fromRGB(mapColors.length == 0 ? 0 : mapColors[mapColor[state]]);
    }

    Collection<BoundingBox> collision(int state) {
        List<List<BoundingBox>> known = shapes;
        if (known == null) {
            shapes = known = readShapes(pack.tables().table("shape"));
        }
        return known.isEmpty() ? List.of() : known.get(collision[state]).stream().map(BoundingBox::clone).toList();
    }

    private static List<List<BoundingBox>> readShapes(PackTables.Table table) {
        List<List<BoundingBox>> shapes = new ArrayList<>();
        if (table.rows() > 0) {
            double[] corners = table.doubles("boxes");
            int[] offsets = table.offsets("boxes");
            for (int shape = 0; shape < table.rows(); shape++) {
                List<BoundingBox> boxes = new ArrayList<>();
                for (int i = offsets[shape]; i < offsets[shape + 1]; i += 6) {
                    boxes.add(new BoundingBox(corners[i], corners[i + 1], corners[i + 2],
                            corners[i + 3], corners[i + 4], corners[i + 5]));
                }
                shapes.add(boxes);
            }
        }
        return shapes;
    }

    HostSoundGroup sounds(int state) {
        Sounds known = sounds;
        if (known == null) {
            PackTables.Table table = pack.tables().table("block_sound");
            known = table.rows() == 0
                    ? new Sounds(new double[1], new double[1], new int[5][1])
                    : new Sounds(table.doubles("volume"), table.doubles("pitch"), new int[][] {table.ints("break"),
                            table.ints("step"), table.ints("place"), table.ints("hit"), table.ints("fall")});
            sounds = known;
        }
        int row = sound[state];
        return new HostSoundGroup((float) known.volume[row], (float) known.pitch[row],
                Arrays.stream(known.events).mapToInt(event -> event[row]).toArray());
    }
}
