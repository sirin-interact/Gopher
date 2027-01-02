package gopher.live.core;

import static gopher.value.Check.same;

import gopher.gen.BlockSet;
import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.NewChunk;
import gopher.gen.Out;
import gopher.gen.PaceChange;
import gopher.gen.PackInfo;
import gopher.gen.Pos;
import gopher.gen.Tree;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import gopher.value.text.Texts;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.function.BiFunction;
import java.util.stream.IntStream;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.entity.EntityType;

/** The part of the fake core for trades, loot, plants and what only clients see. */
public final class CoreExtras {
    private static final int NONE = -1;
    private static final int UP = 1;
    private static final int FIRST_SHOP = -10;
    /** The number of a command block that runs its command. */
    public static final int COMMAND_BLOCK = -9;

    /** The only map that there is. */
    public static final int MAP = 7;

    /** An area of a map that somebody has painted. */
    public record Stroke(int x, int y, int width, int height, byte[] pixels, boolean marked) {}

    private final MemoryCore core;
    private final Map<Integer, Compound> offers = new HashMap<>();
    private final Map<Integer, int[]> trades = new HashMap<>();
    private final Set<Pos> lids = new HashSet<>();
    private final Map<String, byte[]> structures = new HashMap<>();
    /** Each change of a map since somebody asked last. */
    public final List<Stroke> strokes = new java.util.ArrayList<>();
    /** What beings, blocks and worlds say to an order from now on. */
    public final Map<String, Object> answers = new HashMap<>();
    /** What came with the last order of each name. */
    public final Map<String, Object> orders = new HashMap<>();
    public List<PackInfo> packs = List.of();
    /** Makes the land of the game, and how many chunks it was asked for at once. */
    public BiFunction<Integer, Integer, NewChunk> wild;
    public final List<Integer> wilds = new CopyOnWriteArrayList<>();
    private float rate = 20;
    private boolean frozen;
    private int power;

    CoreExtras(MemoryCore core) {
        this.core = core;
    }

    /** The power that all blocks get from now on. Only from above it is strong. */
    public void power(int power) {
        this.power = power;
    }

    /** The shops of plugins that the core knows. */
    public long shops() {
        return offers.keySet().stream().filter(id -> id <= FIRST_SHOP).count();
    }

    /** A customer looks at an offer. */
    public void choose(int player, int offer) {
        trades.get(player)[1] = offer;
    }

    /** Somebody has bought something. */
    public void sell(int merchant, int offer) {
        List<Object> list = new java.util.ArrayList<>(offers.get(merchant).list("Recipes"));
        Compound sold = (Compound) list.get(offer);
        list.set(offer, sold.with("uses", sold.integer("uses", 0) + 1));
        offers.put(merchant, Compound.of("Recipes", list));
    }

    private String player(In in) {
        return core.entity(in.i32()).login;
    }

    void run(int op, In in, Out out) {
        switch (op) {
            case 560 -> {
                String login = player(in);
                UUID id = in.uuid();
                String url = in.str();
                String hash = in.str();
                core.tell(login + " pack " + (url.isEmpty() ? "gone " + (id.equals(new UUID(0, 0)) ? "all" : id)
                        : url + " " + hash + " " + in.bool() + " " + in.opt(prompt -> MemoryCore.nameOf(prompt.bytes()))));
                if (url.isEmpty()) {
                    in.bool();
                    in.opt(In::bytes);
                }
            }
            case 561 -> core.tell(player(in) + " tile " + in.pos() + " " + in.str() + " " + Snbt.print(MemoryCore.nbt(in.bytes())));
            case 562 -> core.tell(player(in) + " crack " + in.i32() + " " + in.pos() + " " + in.i8());
            case 563 -> core.tell(player(in) + " gear " + in.i32() + " " + in.list(In::u8) + " " + in.list(In::item).size());
            case 564 -> core.tell(player(in) + " health " + in.f32() + " " + in.i32() + " " + in.f32());
            case 565 -> core.tell(player(in) + " level " + in.f32() + " " + in.i32());
            case 566 -> core.tell(player(in) + " effect " + in.i32() + " " + in.i32() + " " + in.i32() + " " + in.i32() + " " + in.u8());
            case 567 -> core.tell(player(in) + " status " + in.i32() + " " + in.u8());
            case 568 -> core.tell(player(in) + " happens " + in.u8() + " " + in.f32());
            case 569 -> {
                String login = player(in);
                Pos at = in.pos();
                core.tell(login + " writes " + at + " " + in.bool());
                out.bool(core.world(0).tiles.containsKey(at));
            }
            case 570 -> {
                CoreEntity player = core.entity(in.i32());
                player.title = in.bytes();
            }
            case 571 -> core.tell(player(in) + " number " + in.i16() + " " + in.i16());
            case 572 -> out.bytes(MemoryCore.nbt(offers.getOrDefault(in.i32(), Compound.of("Recipes", List.of()))));
            case 573 -> offers.put(in.i32(), (Compound) MemoryCore.nbt(in.bytes()));
            case 574 -> {
                CoreEntity player = core.entity(in.i32());
                int merchant = in.i32();
                int view = core.open(player, core.add("MERCHANT", 3, menu(), null, null, NONE), in.bytes());
                trades.put(player.id, new int[] {merchant, 0});
                out.i32(view);
            }
            case 575 -> offers.remove(in.i32());
            case 576 -> {
                CoreEntity player = core.entity(in.i32());
                boolean trading = core.inventory(player.top).info.kind().equals("MERCHANT");
                out.opt(trading ? trades.get(player.id) : null, (o, trade) -> {
                    o.i32(trade[0]);
                    o.i32(trade[1]);
                });
            }
            case 584 -> {
                int merchant = in.i32();
                out.ints(java.util.Arrays.stream(core.players()).filter(id -> trades.containsKey(id) && trades.get(id)[0] == merchant
                        && core.inventory(core.entity(id).top).info.kind().equals("MERCHANT")).toArray());
            }
            case 577 -> out.bool(!in.str().contains("nothing"));
            case 578 -> {
                String table = in.str();
                Loc at = MemoryCore.readLoc(in);
                core.tell("loot " + table + " at " + at.x() + " from " + (in.i64() != 0) + " " + in.i32() + " " + in.i32() + " " + in.f32());
                out.list(List.<Item>of(Stacks.toWire(Stacks.of(Material.STONE, 3)), Stacks.toWire(Stacks.of(Material.DIRT, 1))), Out::item);
            }
            case 579 -> {
                UUID id = in.uuid();
                String kind = in.str();
                String name = in.str();
                Compound file = core.files().get(id);
                if (file == null) {
                    throw MemoryCore.error(Err.STATE, "nobody has this id");
                }
                Compound all = file.compound("stats") == null ? Compound.EMPTY : file.compound("stats");
                Compound counts = all.compound(kind) == null ? Compound.EMPTY : all.compound(kind);
                core.files().put(id, file.with("stats", all.with(kind, counts.with(name, in.i32()))));
            }
            case 580 -> {
                in.i32();
                in.pos();
                int face = in.u8();
                out.i32(in.bool() && face != UP ? 0 : power);
            }
            case 581 -> {
                in.i32();
                Pos at = in.pos();
                boolean open = in.bool();
                out.bool(open ? lids.add(at) : lids.remove(at));
            }
            case 582 -> {
                in.i32();
                in.pos();
                out.bool(true);
            }
            case 583 -> {
                Loc at = MemoryCore.readLoc(in);
                int species = in.u8();
                in.i64();
                if (species == Tree.CHORUSPLANT.ordinal()) {
                    throw MemoryCore.error(Err.UNSUPPORTED, "no chorus plants");
                }
                int log = MemoryCore.state(species == Tree.BIRCH.ordinal() ? Material.BIRCH_LOG : Material.OAK_LOG);
                List<BlockSet> trunk = at.y() > 200 ? List.of() : java.util.stream.IntStream.range(0, 4)
                        .mapToObj(i -> new BlockSet((int) at.x(), (int) at.y() + i, (int) at.z(), log)).toList();
                out.list(trunk, (o, block) -> {
                    o.i32(block.x());
                    o.i32(block.y());
                    o.i32(block.z());
                    o.i32(block.s());
                });
            }
            case 601 -> {
                int id = in.i32();
                out.opt(id == MAP ? id : null, (o, map) -> {
                    o.i32(map);
                    o.i32(0);
                    o.i32(0);
                    o.i32(0);
                    o.u8(0);
                    o.bool(false);
                    o.bool(false);
                    o.bool(false);
                });
            }
            case 604 -> {
                in.i32();
                in.u8();
                in.bool();
            }
            case 605 -> {
                in.i32();
                in.i32();
                strokes.add(new Stroke(in.u8(), in.u8(), in.u8(), in.u8(), in.bytes(), in.bool()));
                in.list(mark -> List.of(mark.i32(), mark.i8(), mark.i8(), mark.u8(), mark.opt(In::bytes) == null));
            }
            case 610 -> {
                out.opt(in.i32() == COMMAND_BLOCK ? new Pos(3, 70, 5) : null, (o, at) -> {
                    o.i32(0);
                    o.pos(at);
                    o.bytes(Texts.toBytes(Component.text("Machine")));
                });
            }
            case 640 -> {
                out.f32(rate);
                out.bool(frozen);
                out.i32(0);
                out.i32(0);
            }
            case 641 -> {
                int what = in.u8();
                float value = in.f32();
                switch (PaceChange.values()[what]) {
                    case RATE -> rate = value;
                    case FROZEN -> frozen = value != 0;
                    default -> { }
                }
                out.bool(frozen);
            }
            case 700 -> out.opt(structures.get(in.str()), Out::bytes);
            case 701 -> {
                String name = in.str();
                byte[] file = in.opt(In::bytes);
                if (file == null) {
                    structures.remove(name);
                } else {
                    structures.put(name, file);
                }
            }
            case 702 -> {
                long ticket = in.i64();
                in.bytes();
                out.i64(ticket + 1); // asks three times
                out.bool(ticket == 3);
                out.bytes(new byte[0]);
            }
            case 832 -> {
                in.i32();
                in.i32();
                out.ints(new int[0]);
            }
            case 840 -> out.bool(true);
            // Nobody does anything at once here, and nobody finds anything.
            case 841, 842, 843 -> {
                switch (op) {
                    case 841 -> in.i32();
                    case 842 -> {
                        in.i32();
                        answers.put("open", (byte) (lids.contains(in.pos()) ? 1 : 0));
                    }
                    default -> MemoryCore.readLoc(in);
                }
                String what = in.str();
                orders.put(what, MemoryCore.nbt(in.bytes()));
                out.bytes(NbtWriter.network(answers.getOrDefault(what, Compound.EMPTY)));
            }
            case 892 -> {
                in.i32();
                same(null, in.opt(In::i64));
                int[] x = in.ints();
                int[] z = in.ints();
                wilds.add(x.length);
                out.list(IntStream.range(0, x.length).mapToObj(i -> wild.apply(x[i], z[i])).toList(), (o, made) -> {
                    o.i32(made.x());
                    o.i32(made.z());
                    o.list(made.blocks(), Out::bytes);
                    o.list(made.biomes(), Out::bytes);
                    o.bytes(made.tiles());
                });
            }
            case 847 -> {
                core.forget(in.i32());
                out.bytes(NbtWriter.network(Compound.EMPTY));
            }
            case 704 -> {
                in.bool();
                out.list(packs, (o, pack) -> {
                    o.str(pack.name());
                    o.bytes(pack.about());
                    o.bool(pack.own());
                    o.bool(pack.enabled());
                    o.str(pack.problem());
                    o.u8(pack.source());
                    o.list(pack.features(), Out::str);
                });
            }
            case 844 -> {
                out.bool(true);
                out.list(List.of(Texts.toBytes(Component.text("heard " + in.str()))), Out::bytes);
            }
            case 845 -> {
                out.bytes(in.bytes());
                in.i32();
            }
            case 950 -> {
                double[] sizes = new double[3 * EntityType.values().length];
                Arrays.fill(sizes, 1.5);
                out.doubles(sizes);
            }
            case 951 -> { // sand answers and acts, a fence only answers, and a torch only acts
                byte[] notices = new byte[gopher.value.Values.current().blocks().states().count()];
                notices[MemoryCore.state(Material.SAND)] = 3;
                notices[MemoryCore.state(Material.OAK_FENCE)] = 1;
                notices[MemoryCore.state(Material.TORCH)] = 2;
                out.bytes(notices);
            }
            default -> throw MemoryCore.error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private static int menu() {
        return gopher.boot.HostContext.current().pack().keys("menu").indexOf("minecraft:merchant");
    }
}
