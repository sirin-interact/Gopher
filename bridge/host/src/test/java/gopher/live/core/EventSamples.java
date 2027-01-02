package gopher.live.core;

import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.Out;
import gopher.gen.Pos;
import gopher.gen.Vec;
import gopher.live.Live;
import gopher.live.entity.Entities;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.HostView;
import gopher.live.trade.Merchants;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MerchantRecipe;

/** One example of every event in the schema, made of things that exist in the core. */
public final class EventSamples {
    private static final Pattern STRUCT = Pattern.compile("struct (\\w+) \\{ (.*) }");
    private static final Pattern EVENT = Pattern.compile("event (\\d+) (\\w+)(?: main)?( async)?( cancel)? E\\d \\{ (.*) }");
    private static final Pattern FIELD = Pattern.compile("(?:mut )?(\\w+) (\\S+);");
    /** What an entity has to be in some events. Everywhere else it is a cow. */
    private static final Map<String, String> TYPES = Map.ofEntries(
            Map.entry("PlayerFish.hook", "fishing_bobber"), Map.entry("ProjectileLaunch.id", "arrow"),
            Map.entry("ProjectileHit.id", "arrow"), Map.entry("PotionSplash.id", "splash_potion"),
            Map.entry("HangingPlace.id", "item_frame"), Map.entry("HangingBreak.id", "item_frame"),
            Map.entry("PlayerArmorStand.id", "armor_stand"),
            Map.entry("PlayerFrameChange.id", "item_frame"),
            Map.entry("VehicleDamage.id", "minecart"), Map.entry("VehicleMove.id", "minecart"),
            Map.entry("EntityPlace.id", "minecart"), Map.entry("FireworkExplode.id", "firework_rocket"),
            Map.entry("PlayerElytraBoost.id", "firework_rocket"),
            Map.entry("VehicleEnter.id", "minecart"), Map.entry("ItemSpawn.id", "item"),
            Map.entry("PlayerDropItem.id", "item"), Map.entry("EntityPickupItem.it", "item"),
            Map.entry("InventoryPickupItem.it", "item"), Map.entry("EntityShootBow.id", "skeleton"),
            Map.entry("EntityShootBow.projectile", "arrow"), Map.entry("EntityExplode.id", "tnt"),
            Map.entry("ExplosionPrime.id", "tnt"), Map.entry("EntityTarget.id", "zombie"),
            Map.entry("Shatter.id", "egg"), Map.entry("EntityShear.id", "sheep"), Map.entry("Animal.id", "sheep"),
            Map.entry("EntityTransform.id", "slime"), Map.entry("VehicleDestroy.id", "minecart"),
            Map.entry("LightningStrike.id", "lightning_bolt"), Map.entry("EntityZap.bolt", "lightning_bolt"),
            Map.entry("PlayerExperience.orb", "experience_orb"), Map.entry("Cloud.id", "area_effect_cloud"),
            Map.entry("EntitySheds.it", "item"), Map.entry("VehicleEntityCollision.id", "minecart"),
            Map.entry("VehicleBlockCollision.id", "minecart"), Map.entry("VehicleTick.id", "minecart"),
            Map.entry("OrbMerge.id", "experience_orb"), Map.entry("OrbMerge.into", "experience_orb"),
            Map.entry("BlockDrops.items", "item"), Map.entry("TargetHit.id", "arrow"),
            Map.entry("Cloud.potion", "lingering_potion"), Map.entry("ItemFate.id", "item"), Map.entry("ItemFate.into", "item"),
            Map.entry("TradeDone.id", "villager"), Map.entry("VillagerOffer.id", "villager"),
            Map.entry("VillagerJob.id", "villager"), Map.entry("PlayerThrow.id", "snowball"),
            Map.entry("Barter.id", "piglin"), Map.entry("MountJump.id", "horse"), Map.entry("SpellCast.id", "evoker"),
            Map.entry("PiglinRage.id", "zombified_piglin"), Map.entry("WardenRage.id", "warden"), Map.entry("BatSleeps.id", "bat"),
            Map.entry("StriderShivers.id", "strider"), Map.entry("DragonPhase.id", "ender_dragon"), Map.entry("RaidWave.wave", "pillager"),
            Map.entry("CreeperLit.id", "creeper"), Map.entry("FuseLit.id", "tnt_minecart"), Map.entry("TrapSprings.id", "skeleton_horse"),
            Map.entry("SlimeHops.id", "slime"), Map.entry("EndermanDares.id", "enderman"),
            Map.entry("EndermanEscapes.id", "enderman"), Map.entry("TurtleGoes.id", "turtle"), Map.entry("TurtleDigs.id", "turtle"),
            Map.entry("TurtleLays.id", "turtle"), Map.entry("WitchPotion.id", "witch"), Map.entry("FishPuffs.id", "pufferfish"),
            Map.entry("DragonSpits.id", "ender_dragon"), Map.entry("DragonSpits.ball", "dragon_fireball"),
            Map.entry("DragonBallHits.id", "dragon_fireball"), Map.entry("DragonBallHits.cloud", "area_effect_cloud"),
            Map.entry("DragonBreathes.id", "ender_dragon"), Map.entry("DragonBreathes.cloud", "area_effect_cloud"),
            Map.entry("ElderAppears.id", "elder_guardian"), Map.entry("ShulkerSplits.id", "shulker"), Map.entry("ShulkerSplits.parent", "shulker"),
            Map.entry("CubeSwallows.id", "sulfur_cube"), Map.entry("HookState.id", "fishing_bobber"), Map.entry("PetMourned.id", "wolf"),
            Map.entry("BellReveals.id", "pillager"), Map.entry("GolemSorts.id", "copper_golem"),
            Map.entry("WaterSplash.id", "splash_potion"));
    /** Entities that change what an event is about, and are missing here. */
    private static final Set<String> NOBODY = Set.of("EntityPickupItem.arrow", "ItemWear.orb", "BlockDispense.onto");
    /** Events of several kinds are tried once for each that can be forbidden. */
    private static final Map<String, int[]> KINDS = Map.of("Animal", new int[] {0, 1, 2, 3}, "PlayerExperience", new int[] {0},
            "Cook", new int[] {0, 2}, "SlimeHops", new int[] {0, 1, 2, 3}, "WitchPotion", new int[] {0, 1, 2});
    /** Blocks that an event is about. Everywhere else it is stone. */
    private static final Map<String, Material> BLOCKS = Map.ofEntries(Map.entry("SignChange", Material.OAK_SIGN),
            Map.entry("PlayerBedEnter", Material.RED_BED), Map.entry("BlockDispense", Material.DISPENSER),
            Map.entry("BlockRedstone", Material.REDSTONE_WIRE), Map.entry("PlayerOpenSign", Material.OAK_SIGN),
            Map.entry("Cook", Material.FURNACE), Map.entry("Brew", Material.BREWING_STAND),
            Map.entry("CauldronLevel", Material.CAULDRON), Map.entry("CrafterCraft", Material.CRAFTER),
            Map.entry("LecternTake", Material.LECTERN), Map.entry("LecternInsert", Material.LECTERN),
            Map.entry("LecternPage", Material.LECTERN),
            Map.entry("LootRefill", Material.CHEST), Map.entry("NotePlays", Material.NOTE_BLOCK),
            Map.entry("WorkBegins", Material.BREWING_STAND), Map.entry("BeaconShines", Material.BEACON));
    /** Items that an event is about. Everywhere else they are stones. */
    private static final Map<String, Material> ITEMS =
            Map.of("PlayerEditBook", Material.WRITABLE_BOOK, "LecternInsert", Material.WRITTEN_BOOK);
    /** Events about a window that has to be open. */
    private static final Set<String> WINDOWS = Set.of("TakeMade", "WindowChoice", "TradeSelect", "TradeQuote", "AnvilWear");
    private static final Pos PLACE = new Pos(4, 100, 4);

    /** An event of the schema. */
    public final class Kind {
        private final int number;
        private final String name;
        private final boolean async;
        private final boolean cancellable;
        private final List<String[]> fields;
        private final int what;

        private Kind(Matcher line, int what) {
            this.what = what;
            number = Integer.parseInt(line.group(1));
            name = line.group(2);
            async = line.group(3) != null;
            cancellable = line.group(4) != null;
            fields = fields(line.group(5));
        }

        public int number() {
            return number;
        }

        public String name() {
            return name;
        }

        public boolean async() {
            return async;
        }

        public boolean cancellable() {
            return cancellable;
        }

        public void write(Out out) {
            switch (name) {
                case "PrepareAnvil", "AnvilWear" -> player.openAnvil(null, true);
                case "TakeMade" -> player.openSmithingTable(null, true);
                case "WindowChoice" -> player.openLoom(null, true);
                case "TradeSelect", "TradeQuote" -> player.openMerchant(Bukkit.createMerchant(), true);
                case "Enchant" -> player.openEnchanting(null, true);
                case "PrepareResult", "CraftItem" -> player.closeInventory();
                case "LecternTake", "LecternPage" ->
                        player.openInventory(Bukkit.createInventory(null, InventoryType.LECTERN));
                default -> { }
            }
            for (World world : List.of(Bukkit.getWorlds().getFirst(), player.getWorld())) {
                world.getBlockAt(PLACE.x(), PLACE.y(), PLACE.z())
                        .setType(BLOCKS.getOrDefault(name, Material.STONE));
            }
            fields.forEach(field -> {
                if (field[0].equals("what") && KINDS.containsKey(name)) {
                    out.u8(what);
                } else {
                    EventSamples.this.write(out, name, field[0], field[1]);
                }
            });
        }
    }

    private final Map<String, List<String[]>> structs = new HashMap<>();
    private final List<Kind> kinds = new ArrayList<>();
    private final MemoryCore core;
    private final Player player;

    public EventSamples(Path schema, MemoryCore core) throws IOException {
        this.core = core;
        player = Bukkit.getOnlinePlayers().iterator().next();
        for (String line : Files.readAllLines(schema)) {
            Matcher struct = STRUCT.matcher(line);
            Matcher event = EVENT.matcher(line);
            if (struct.matches()) {
                structs.put(struct.group(1), fields(struct.group(2)));
            } else if (event.matches()) {
                for (int what : KINDS.getOrDefault(event.group(2), new int[1])) {
                    kinds.add(new Kind(event, what));
                }
            } else if (line.startsWith("event ")) {
                throw new IOException("unreadable " + line);
            }
        }
    }

    private static List<String[]> fields(String text) {
        List<String[]> fields = new ArrayList<>();
        for (Matcher field = FIELD.matcher(text); field.find();) {
            fields.add(new String[] {field.group(1), field.group(2)});
        }
        return fields;
    }

    public List<Kind> kinds() {
        return kinds;
    }

    private void write(Out out, String event, String name, String type) {
        if (type.startsWith("opt<")) {
            out.opt(type, (o, ignored) -> write(o, event, name, type.substring(4, type.length() - 1)));
            return;
        }
        if (type.startsWith("list<")) {
            out.list(List.of(type), (o, ignored) -> write(o, event, name, type.substring(5, type.length() - 1)));
            return;
        }
        switch (type) {
            case "player" -> out.i32(player.getEntityId());
            case "entity" -> out.i32(entity(event, name));
            case "world" -> out.i32(0);
            case "state" -> out.i32(MemoryCore.state(event.equals("NotePlays") ? Material.NOTE_BLOCK : event.equals("AnvilWear") ? Material.CHIPPED_ANVIL : Material.STONE));
            case "inv" -> out.i32(inventory());
            case "i32", "u32" -> out.i32(name.equals("view") && (event.startsWith("Lectern") || WINDOWS.contains(event))
                    ? ((HostView) player.getOpenInventory()).id() : 0);
            case "i64" -> out.i64(0);
            case "u16", "i16" -> out.u16(1);
            case "u8", "i8" -> out.u8(1);
            case "f32" -> out.f32(1);
            case "f64" -> out.f64(1);
            case "bool" -> out.bool(true);
            case "str" -> out.str(event.equals("WorkBegins") ? "" : text(name));
            case "text" -> out.bytes(Texts.toBytes(Component.text(name)));
            case "bytes", "nbt" -> out.bytes(event.equals("TradeDone") || event.equals("VillagerOffer") ? offer()
                    : name.equals("raid") ? raid() : new byte[0]);
            case "uuid" -> out.uuid(new UUID(5, number()));
            case "item" -> out.item(new Item(MemoryCore.item(ITEMS.getOrDefault(event, Material.STONE)), 1, new byte[0]));
            case "pos" -> out.pos(PLACE);
            case "vec" -> out.vec(new Vec(0, 1, 0));
            case "Loc" -> MemoryCore.writeLoc(out, new Loc(0, 4, 101, 4, 0, 0));
            case "EntityInfo" -> writeEntity(out, event);
            default -> structs.get(type).forEach(field -> write(out, event, field[0], field[1]));
        }
    }

    private static byte[] raid() {
        return NbtWriter.network(Compound.of("id", 1).with("status", "ongoing").with("center", new int[] {4, 100, 4}));
    }

    private static byte[] offer() {
        MerchantRecipe offer = new MerchantRecipe(new ItemStack(Material.STONE), 1);
        offer.addIngredient(new ItemStack(Material.DIRT));
        return Merchants.written(offer);
    }

    private int entity(String event, String name) {
        if (NOBODY.contains(event + '.' + name)) {
            return Entities.NOBODY;
        }
        return switch (name) {
            case "by", "sender" -> player.getEntityId();
            default -> core.spawn(TYPES.getOrDefault(event + '.' + name, "cow"), new Loc(0, 4, 101, 4, 0, 0));
        };
    }

    /** Whoever logs in is not in the core yet. */
    private void writeEntity(Out out, String event) {
        if (event.equals("PlayerLogin")) {
            MemoryCore.writeEntity(out, new CoreEntity(-1, new UUID(6, number()), MemoryCore.entityType("player"),
                    new Loc(0, 4, 101, 4, 0, 0)).info());
        } else {
            MemoryCore.writeEntity(out, Live.core().entityInfo(entity(event, "")));
        }
    }

    private int number() {
        return 1_000_000 + core.uses().size();
    }

    private int inventory() {
        return ((HostInventory) player.getEnderChest()).id();
    }

    private static String text(String name) {
        return switch (name) {
            case "cause", "reason" -> "CUSTOM";
            case "address" -> "127.0.0.1:50000";
            case "host" -> "localhost";
            case "channel" -> "gopher:test";
            case "table" -> "minecraft:chests/simple_dungeon";
            case "clock" -> "minecraft:overworld";
            case "rule" -> "minecraft:keep_inventory";
            case "v" -> "true";
            case "recipe" -> "minecraft:stick";
            case "advancement" -> "gopher:first";
            case "line" -> "/help";
            case "choice" -> "minecraft:creeper";
            case "why" -> "FINISHED";
            case "group" -> "gopher:test";
            case "kind" -> "minecraft:mined";
            case "job" -> "minecraft:farmer";
            case "names", "what" -> "minecraft:igloo";
            case "name" -> "minecraft:stone";
            case "id" -> "gopher:test";
            default -> name;
        };
    }
}
