package gopher.live.core;

import gopher.gen.AttrMod;
import gopher.gen.AttrState;
import gopher.gen.EntityInfo;
import gopher.gen.Flag;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.Num;
import gopher.gen.PlayerInfo;
import gopher.gen.Profile;
import gopher.gen.Vec;
import gopher.value.nbt.Compound;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/** An entity or a player in the memory of the fake core. */
final class CoreEntity {
    static final int CARRIED = 43;
    private static final int GEAR = 8;

    int id;
    final UUID uuid;
    final int type;
    final double[] numbers = new double[Num.values().length];
    final Map<String, Object> fields = new HashMap<>();
    final Map<Integer, int[]> effects = new LinkedHashMap<>();
    final Map<Integer, AttrState> attributes = new HashMap<>();
    final List<Integer> riders = new ArrayList<>();
    final Item[] gear = empty(GEAR);
    Compound data = Compound.EMPTY;
    Loc at;
    Vec velocity = new Vec(0, 0, 0);
    byte[] name;
    boolean added = true;
    boolean seen;

    /** The rest is only for players. */
    String login;
    boolean forcedHome;
    Item[] carried;
    int inventoryRevision = 1;
    int[] inventoryWrites;
    Item cursor = Item.EMPTY;
    int view;
    int top;
    byte[] title;
    Loc home;

    CoreEntity(int id, UUID uuid, int type, Loc at) {
        this.id = id;
        this.uuid = uuid;
        this.type = type;
        this.at = at;
        for (Num none : List.of(Num.VEHICLE, Num.KILLER, Num.TARGET, Num.LEASHHOLDER, Num.SPECTATED)) {
            set(none, -1);
        }
        set(Num.HEALTH, 20);
        set(Num.MAXHEALTH, 20);
        set(Num.AIR, 300);
        set(Num.MAXAIR, 300);
        set(Num.WIDTH, 0.6);
        set(Num.HEIGHT, 1.8);
        set(Num.EYEHEIGHT, 1.62);
        set(Num.FOOD, 20);
        set(Num.SATURATION, 5);
        set(Num.FLYSPEED, 0.1);
        set(Num.WALKSPEED, 0.2);
        set(Num.VIEWDISTANCE, 10);
        set(Num.SIMULATIONDISTANCE, 10);
        set(Num.PING, 25);
        flag(Flag.COLLIDES, true);
        flag(Flag.ONGROUND, true);
        flag(Flag.PERSISTENT, true);
    }

    static Item[] empty(int size) {
        Item[] items = new Item[size];
        Arrays.fill(items, Item.EMPTY);
        return items;
    }

    double get(Num what) {
        return numbers[what.ordinal()];
    }

    void set(Num what, double value) {
        numbers[what.ordinal()] = value;
    }

    int flags() {
        return (int) get(Num.FLAGS);
    }

    void flag(Flag flag, boolean on) {
        int bit = 1 << flag.ordinal();
        set(Num.FLAGS, on ? flags() | bit : flags() & ~bit);
    }

    EntityInfo info() {
        return new EntityInfo(id, uuid, type, at, velocity, flags(), name);
    }

    PlayerInfo player() {
        return new PlayerInfo(info(), login, new Profile(uuid, login, List.of()), "en_us", (int) get(Num.MODE),
                "127.0.0.1:50000", 0, 0);
    }

    byte[] effects() {
        ByteBuffer out = ByteBuffer.allocate(4 + 13 * effects.size()).order(ByteOrder.LITTLE_ENDIAN);
        out.putInt(effects.size());
        effects.forEach((effect, values) ->
                out.putInt(effect).putInt(values[0]).putInt(values[1]).put((byte) values[2]));
        return out.array();
    }

    void attribute(int attribute, double base, List<AttrMod> modifiers) {
        attributes.put(attribute, new AttrState(base, base, modifiers));
    }
}
