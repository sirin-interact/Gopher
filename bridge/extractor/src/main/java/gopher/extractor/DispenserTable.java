package gopher.extractor;

import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.constant;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.simpleName;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalInt;

/** What a dispenser does with each item. Java code up to 26.3; the behaviour names are those of the data-driven form. */
final class DispenserTable {
    private static final int EVENT_LAUNCH = 1002;
    private static final Map<Integer, String> LAUNCH_SOUNDS = Map.of(EVENT_LAUNCH, "", 1004, "entity.firework_rocket.shoot",
        1018, "entity.blaze.shoot", 1051, "entity.wind_charge.throw");

    private static final Map<String, List<String>> KINDS_BY_CLASS = Map.of(
        "BoatDispenseItemBehavior", List.of("place_boat", "drop_item"),
        "MinecartDispenseItemBehavior", List.of("place_minecart", "drop_item"),
        "ProjectileDispenseBehavior", List.of("shoot_projectile"),
        "EquipmentDispenseItemBehavior", List.of("equip", "drop_item"),
        "SpawnEggItemBehavior", List.of("spawn_mob"),
        "ShulkerBoxDispenseBehavior", List.of("place_block"),
        "ShearsDispenseItemBehavior", List.of("shear"),
        "FlintAndSteelDispenseItemBehavior", List.of("ignite"),
        "SulfurCubeBlockDispenseItemBehavior", List.of("equip_sulfur_cube", "drop_item"),
        "DefaultDispenseItemBehavior", List.of("drop_item"));

    private static final Map<String, List<String>> KINDS_BY_ITEM = Map.ofEntries(
        Map.entry("armor_stand", List.of("place_armor_stand")),
        Map.entry("chest", List.of("equip_chest", "drop_item")),
        Map.entry("bucket", List.of("fill_bucket", "drop_item")),
        Map.entry("flint_and_steel", List.of("ignite")),
        Map.entry("bone_meal", List.of("grow_plant")),
        Map.entry("tnt", List.of("spawn_tnt")),
        Map.entry("wither_skeleton_skull", List.of("spawn_wither_from_wither_skeleton_skull", "equip")),
        Map.entry("carved_pumpkin", List.of("spawn_golem_from_carved_pumpkin", "equip")),
        Map.entry("glass_bottle", List.of("fill_bottle", "drop_item")),
        Map.entry("glowstone", List.of("charge_respawn_anchor", "drop_item")),
        Map.entry("brush", List.of("brush_armadillo")),
        Map.entry("honeycomb", List.of("transform_block", "drop_item")),
        Map.entry("potion", List.of("convert_to_mud", "drop_item")),
        Map.entry("shears", List.of("shear")));

    private record Shot(float power, float uncertainty, double scale, double offsetY, String sound) {
    }

    private final Game game;
    private final Pack pack;

    DispenserTable(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    void write() {
        boolean isData = game.registries.containsKey("dispense_behavior");
        for (Object item : Game.values(game.items)) {
            if (isData) {
                fromComponent(item);
            } else {
                fromCode(item);
            }
        }
    }

    private void row(Object item, String name, List<String> kinds, Shot shot) {
        Pack.Table t = pack.table("dispense");
        t.uint("item", Game.id(game.items, item)).string("name", name).strings("kinds", kinds);
        if (shot != null) {
            t.float32("power", shot.power)
                .float32("uncertainty", shot.uncertainty)
                .float32("scale", (float) shot.scale)
                .float32("offset_y", (float) (Math.rint(shot.offsetY * 1e6) / 1e6))
                .uint("sound", shot.sound.isEmpty() ? 0 : game.namedSound(shot.sound));
        }
        t.end();
    }

    private void fromComponent(Object item) {
        Object types = game.registry("dispense_behavior_type");
        Object component = game.component(item, "dispense_behavior");
        String name = "";
        Object steps = List.of();
        if (component != null && game.holderType.isInstance(component)) {
            name = Game.shortName(Game.holderId(component));
            steps = Game.holderValue(component);
        } else if (component != null) {
            Object key = game.keyType.isInstance(component) ? component : call(component, "key");
            steps = call(game.registry("dispense_behavior"), "getValueOrThrow", key);
        }
        List<String> kinds = new ArrayList<>();
        Shot shot = null;
        for (Object step : (Iterable<?>) steps) {
            kinds.add(Game.name(types, call(step, "codec")));
            if (simpleName(step.getClass()).startsWith("ShootProjectile")) {
                shot = new Shot(asFloat(call(step, "power")), asFloat(call(step, "uncertainty")), asDouble(call(step, "scale")),
                    asDouble(get(call(step, "offset"), "y")), soundName(call(step, "sound")));
            }
        }
        row(item, name, kinds, shot);
    }

    private String soundName(Object reference) {
        Object sound = reference instanceof Optional<?> o ? o.orElse(null) : reference;
        return sound == null ? "" : Game.name(game.sounds, Game.holderValue(call(sound, "sound")));
    }

    private void fromCode(Object item) {
        Class<?> dispenser = game("world.level.block.DispenserBlock");
        Object behaviour = ((Map<?, ?>) getStatic(dispenser, "DISPENSER_REGISTRY")).get(item);
        if (behaviour == null || behaviour == getStatic(dispenser, "DEFAULT_BEHAVIOR")) {
            behaviour = callStatic(dispenser, "getDefaultDispenseMethod", construct(game("world.item.ItemStack"), item));
        }
        String type = simpleName(behaviour.getClass());
        String name = Game.name(game.items, item);
        List<String> kinds = KINDS_BY_CLASS.containsKey(type) ? KINDS_BY_CLASS.get(type) : kindsOf(name);
        if (kinds == null) {
            pack.warn("dispenser behaviour of " + name + " is the unknown class " + type);
            kinds = List.of("drop_item");
        }
        row(item, "", kinds, type.equals("ProjectileDispenseBehavior") ? shot(name, get(behaviour, "dispenseConfig")) : null);
    }

    private static List<String> kindsOf(String item) {
        if (item.endsWith("_bucket")) {
            return List.of("empty_bucket", "drop_item");
        }
        if (item.endsWith("_spawn_egg")) {
            return List.of("spawn_mob");
        }
        return KINDS_BY_ITEM.get(item);
    }

    private Shot shot(String item, Object config) {
        double[] east = muzzle(config, "EAST");
        double[] north = muzzle(config, "NORTH");
        double scale = east[0] - 0.5;
        if (differ(0.5 - north[2], scale) || differ(east[1], north[1]) || differ(east[2], 0.5)) {
            pack.warn("dispenser shoots " + item + " from an unknown position");
        }
        Object override = call(config, "overrideDispenseEvent");
        int event = override instanceof OptionalInt o ? o.orElse(EVENT_LAUNCH) : ((Optional<?>) override).map(Reflect::asInt).orElse(EVENT_LAUNCH);
        if (!LAUNCH_SOUNDS.containsKey(event)) {
            pack.warn("dispenser event " + event + " of " + item + " is unknown");
        }
        return new Shot(asFloat(call(config, "power")), asFloat(call(config, "uncertainty")), scale, east[1] - 0.5, LAUNCH_SOUNDS.getOrDefault(event, ""));
    }

    private static boolean differ(double a, double b) {
        return Math.abs(a - b) > 1e-9;
    }

    private double[] muzzle(Object config, String facing) {
        Object direction = constant(game("core.Direction"), facing);
        Object state = game.defaultStateOf("dispenser");
        Object turned = call(state, "setValue", Game.property(state, "facing"), direction);
        Object source = construct(game("core.dispenser.BlockSource"), null, game.origin, turned, null);
        Object position = call(call(config, "positionFunction"), "getDispensePosition", source, direction);
        return new double[]{asDouble(call(position, "x")), asDouble(call(position, "y")), asDouble(call(position, "z"))};
    }
}
