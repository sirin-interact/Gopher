package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.constants;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.hasMethod;
import static gopher.extractor.Reflect.invoke;
import static gopher.extractor.Reflect.ordinal;

import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.function.Predicate;

/** One row per block state, in global state id order. */
final class StateTable {
    /** The order used by the pack; the game renamed and reordered this enum in 26.3. */
    static final List<String> PUSH_REACTIONS = List.of("push_pull", "push", "popped", "immoveable", "ignore_entity");
    private static final Map<String, String> OLD_PUSH_REACTIONS = Map.of("normal", "push_pull", "destroy", "popped", "block", "immoveable",
        "ignore", "ignore_entity", "push_only", "push");
    /** Pistons test for these blocks by name in versions that have the old enum. */
    private static final Set<String> IMMOVEABLE_BY_NAME = Set.of("obsidian", "crying_obsidian", "respawn_anchor", "reinforced_deepslate");

    private final Game game;
    private final Pack pack;
    private final Shapes shapes;
    private final LinkedHashMap<String, Predicate<Object>> flags = new LinkedHashMap<>();
    private final Map<Object, Integer> fluidRows = new HashMap<>();
    private final Map<Object, Integer> soundRows = new HashMap<>();
    private final Map<List<Integer>, Integer> spawnRules = new LinkedHashMap<>();

    private final Class<?> world = game("world.level.BlockGetter");
    private final Class<?> position = game("core.BlockPos");
    private final Class<?> context = game("world.phys.shapes.CollisionContext");
    private final Object neutral = callStatic(context, "empty");
    private final List<Object> unusualContexts = unusualContexts();
    private final Object farPosition = construct(position, 7, 0, 3);

    private final Method shape = getter("getShape", world, position, context);
    private final Method collision = getter("getCollisionShape", world, position, context);
    private final Method visual = getter("getVisualShape", world, position, context);
    private final Method occlusion = getter("getOcclusionShape");
    private final Method support = getter("getBlockSupportShape", world, position);
    private final Method interaction = getter("getInteractionShape", world, position);
    private final Method sturdy = getter("isFaceSturdy", world, position, game("core.Direction"), game("world.level.block.SupportType"));
    private final Method offset = getter("getOffset", position);
    private final Method validSpawn = getter("isValidSpawn", world, position, game("world.entity.EntityType"));
    private final Method destroySpeed = getter("getDestroySpeed", world, position);
    private final Method mapColor = getter("getMapColor", world, position);
    private final Method light = getter("getLightEmission");
    private final Method dampening = getterRenamed("getLightDampening", "getLightBlock");
    private final Method push = getter("getPistonPushReaction");
    private final Method instrument = getter("instrument");
    private final Method fluid = getter("getFluidState");
    private final Method sound = getterRenamed("getSounds", "getSoundType");
    private final Method rotate = getter("rotate", game("world.level.block.Rotation"));
    private final Method mirror = getter("mirror", game("world.level.block.Mirror"));

    StateTable(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
        this.shapes = new Shapes(pack);
        defineFlags();
    }

    private Method getter(String name, Class<?>... parameters) {
        for (Class<?> type = game("world.level.block.state.BlockState"); type != null; type = type.getSuperclass()) {
            try {
                Method m = type.getDeclaredMethod(name, parameters);
                m.setAccessible(true);
                return m;
            } catch (NoSuchMethodException e) {
                continue;
            }
        }
        throw new Reflect.Missing("BlockState." + name);
    }

    private Method getterRenamed(String newName, String oldName) {
        try {
            return getter(newName);
        } catch (Reflect.Missing e) {
            return getter(oldName);
        }
    }

    /** Bit numbers follow the order of definition. Flags without a test are set while shapes are read. */
    private void defineFlags() {
        flag("air", "isAir");
        flag("replaceable", "canBeReplaced");
        flag("solid", "isSolid");
        flag("can_occlude", "canOcclude");
        flag("solid_render", "isSolidRender");
        flag("shape_light_occlusion", "useShapeForLightOcclusion");
        flag("skylight_down", "propagatesSkylightDown");
        flag("requires_tool", "requiresCorrectToolForDrops");
        flag("random_ticks", "isRandomlyTicking");
        flag("ignited_by_lava", "ignitedByLava");
        flag("liquid", "liquid");
        flags.put("redstone_conductor", inWorld("isRedstoneConductor"));
        flags.put("suffocating", inWorld("isSuffocating"));
        flag("signal_source", "isSignalSource");
        flag("analog_output", "hasAnalogOutputSignal");
        flag("block_entity", "hasBlockEntity");
        flag("large_collision", "hasLargeCollisionShape");
        flags.put("full_collision", inWorld("isCollisionShapeFullBlock"));
        flag("terrain_particles", "shouldSpawnTerrainParticles");
        flags.put("post_process", postProcess());
        for (Object kind : constants(game("world.level.pathfinder.PathComputationType"))) {
            Method pathfindable = getter("isPathfindable", kind.getClass());
            flags.put("path_" + Game.lowerName(kind), s -> asBool(invoke(pathfindable, s, kind)));
        }
        flags.put("respawnable", s -> asBool(call(call(s, "getBlock"), "isPossibleToRespawnInThis", s)));
        flags.put("context_collision", null);
        flags.put("context_outline", null);
        flags.put("outline_offset", null);
        flags.put("collision_offset", null);
        flags.put("fluid_random_ticks", s -> asBool(call(invoke(fluid, s), "isRandomlyTicking")));
        flags.put("view_blocking", viewBlocking());
        flags.put("emissive", emissive());
        Pack.Table t = pack.table("state_flag");
        flags.keySet().forEach(name -> t.string("name", name).end());
    }

    private void flag(String name, String method) {
        Method m = getter(method);
        flags.put(name, s -> asBool(invoke(m, s)));
    }

    private Predicate<Object> inWorld(String method) {
        Method m = getter(method, world, position);
        return s -> asBool(invoke(m, s, game.emptyWorld, game.origin));
    }

    private Predicate<Object> postProcess() {
        if (hasMethod(game.stateType, "getPostProcessPos", 2)) {
            Method m = getter("getPostProcessPos", world, position);
            return s -> invoke(m, s, game.emptyWorld, game.origin) != null;
        }
        return inWorld("hasPostProcess");
    }

    private Predicate<Object> viewBlocking() {
        if (!hasMethod(game.stateType, "isViewBlocking", 3)) {
            return inWorld("isViewBlocking");
        }
        Class<?> boxType = game("world.phys.AABB");
        Object eye = construct(boxType, 0.45, 0.45, 0.45, 0.55, 0.55, 0.55);
        Method m = getter("isViewBlocking", world, position, boxType);
        return s -> asBool(invoke(m, s, game.emptyWorld, game.origin, eye));
    }

    private Predicate<Object> emissive() {
        if (!hasMethod(game.stateType, "emissiveRendering", 0)) {
            return inWorld("emissiveRendering");
        }
        Method m = getter("emissiveRendering");
        return s -> asBool(invoke(m, s));
    }

    private long bit(String flag) {
        int n = 0;
        for (String name : flags.keySet()) {
            if (name.equals(flag)) {
                return 1L << n;
            }
            n++;
        }
        throw new IllegalArgumentException("unknown flag " + flag);
    }

    void write() {
        Object[] rotations = constants(game("world.level.block.Rotation"));
        Object[] mirrors = constants(game("world.level.block.Mirror"));
        List<Predicate<Object>> heightmaps = heightmapTests();
        List<Object> entityTypes = Game.values(game.entityTypes);
        Object quarterTurn = rotations[1];
        Object halfTurn = rotations[2];

        Pack.Table t = pack.table("state");
        int count = game.stateCount();
        for (int id = 0; id < count; id++) {
            Object s = game.state(id);
            Outline outline = outline(s);
            Object turned = invoke(rotate, s, quarterTurn);
            if (invoke(rotate, turned, quarterTurn) != invoke(rotate, s, halfTurn)) {
                pack.warn("state " + id + ": a half turn is not two quarter turns");
            }
            t.float32("destroy_speed", asFloat(invoke(destroySpeed, s, game.emptyWorld, game.origin)))
                .uint("light", asInt(invoke(light, s)))
                .uint("dampening", asInt(invoke(dampening, s)))
                .uint("flags", flagBits(s) | outline.flags)
                .uint("heightmaps", heightmapBits(heightmaps, s))
                .uint("collision", shapes.row(outline.collision))
                .uint("outline", shapes.row(outline.shape))
                .uint("occlusion", shapes.row(invoke(occlusion, s)))
                .uint("support", shapes.row(invoke(support, s, game.emptyWorld, game.origin)))
                .uint("interaction", shapes.row(invoke(interaction, s, game.emptyWorld, game.origin)))
                .uint("visual", shapes.row(invoke(visual, s, game.emptyWorld, game.origin, neutral)))
                .uint("sturdy", sturdyBits(s))
                .uint("spawn_rule", spawnRule(s, entityTypes))
                .uint("fluid", fluidRow(invoke(fluid, s)))
                .uint("push", pushReaction(s))
                .uint("map_color", asInt(get(invoke(mapColor, s, game.emptyWorld, game.origin), "id")))
                .uint("sound", soundRow(invoke(sound, s)))
                .uint("instrument", ordinal(invoke(instrument, s)))
                .uint("rotate_cw90", game.stateId(turned))
                .uint("mirror_lr", game.stateId(invoke(mirror, s, mirrors[1])))
                .uint("mirror_fb", game.stateId(invoke(mirror, s, mirrors[2])))
                .end();
        }
        Pack.Table rules = pack.table("spawn_rule");
        spawnRules.keySet().forEach(types -> rules.uints("entity_types", types).end());
    }

    private long flagBits(Object state) {
        long bits = 0;
        int n = 0;
        for (Predicate<Object> test : flags.values()) {
            if (test != null && test.test(state)) {
                bits |= 1L << n;
            }
            n++;
        }
        return bits;
    }

    @SuppressWarnings("unchecked")
    private static List<Predicate<Object>> heightmapTests() {
        List<Predicate<Object>> out = new ArrayList<>();
        for (Object type : constants(game("world.level.levelgen.Heightmap$Types"))) {
            out.add((Predicate<Object>) call(type, "isOpaque"));
        }
        return out;
    }

    private static int heightmapBits(List<Predicate<Object>> tests, Object state) {
        int bits = 0;
        for (int i = 0; i < tests.size(); i++) {
            bits |= tests.get(i).test(state) ? 1 << i : 0;
        }
        return bits;
    }

    private long sturdyBits(Object state) {
        Object[] kinds = constants(game("world.level.block.SupportType"));
        long bits = 0;
        int n = 0;
        for (Object face : constants(game("core.Direction"))) {
            for (Object kind : kinds) {
                if (asBool(invoke(sturdy, state, game.emptyWorld, game.origin, face, kind))) {
                    bits |= 1L << n;
                }
                n++;
            }
        }
        return bits;
    }

    private int spawnRule(Object state, List<Object> entityTypes) {
        List<Integer> allowed = new ArrayList<>();
        for (int i = 0; i < entityTypes.size(); i++) {
            if (asBool(invoke(validSpawn, state, game.emptyWorld, game.origin, entityTypes.get(i)))) {
                allowed.add(i);
            }
        }
        return spawnRules.computeIfAbsent(allowed, k -> spawnRules.size());
    }

    private int pushReaction(Object state) {
        String name = Game.enumName(invoke(push, state));
        if (name.equals("normal") && IMMOVEABLE_BY_NAME.contains(Game.name(game.blocks, call(state, "getBlock")))) {
            name = "immoveable";
        }
        int index = PUSH_REACTIONS.indexOf(OLD_PUSH_REACTIONS.getOrDefault(name, name));
        if (index < 0) {
            throw new IllegalStateException("unknown push reaction " + name);
        }
        return index;
    }

    private record Outline(double[] shape, double[] collision, long flags) {
    }

    private Outline outline(Object state) {
        double[] shapeHere = boxes(shape, state, game.origin, neutral);
        double[] collisionHere = boxes(collision, state, game.origin, neutral);
        long bits = 0;
        for (Object other : unusualContexts) {
            if (!Arrays.equals(boxes(collision, state, game.origin, other), collisionHere)) {
                bits |= bit("context_collision");
            }
            if (!Arrays.equals(boxes(shape, state, game.origin, other), shapeHere)) {
                bits |= bit("context_outline");
            }
        }
        double[] offsetHere = coordinates(invoke(offset, state, game.origin));
        double[] offsetThere = coordinates(invoke(offset, state, farPosition));
        if (Arrays.equals(offsetHere, offsetThere)) {
            return new Outline(shapeHere, collisionHere, bits);
        }
        double[] shapeThere = boxes(shape, state, farPosition, neutral);
        double[] collisionThere = boxes(collision, state, farPosition, neutral);
        double[] plainShape = shapeHere;
        double[] plainCollision = collisionHere;
        if (!Arrays.equals(shapeHere, shapeThere)) {
            bits |= bit("outline_offset");
            plainShape = commonShape(state, shapeHere, offsetHere, shapeThere, offsetThere);
        }
        if (!Arrays.equals(collisionHere, collisionThere)) {
            bits |= bit("collision_offset");
            plainCollision = commonShape(state, collisionHere, offsetHere, collisionThere, offsetThere);
        }
        return new Outline(plainShape, plainCollision, bits);
    }

    private double[] commonShape(Object state, double[] here, double[] offsetHere, double[] there, double[] offsetThere) {
        double[] plain = Shapes.without(here, offsetHere);
        if (!Arrays.equals(plain, Shapes.without(there, offsetThere))) {
            pack.warn("shape of " + state + " changes with its position");
        }
        return plain;
    }

    private double[] boxes(Method getter, Object state, Object at, Object seenBy) {
        return Shapes.boxes(invoke(getter, state, game.emptyWorld, at, seenBy));
    }

    private static double[] coordinates(Object vector) {
        return new double[]{asDouble(get(vector, "x")), asDouble(get(vector, "y")), asDouble(get(vector, "z"))};
    }

    /** Contexts that answer unlike the neutral one, to detect shapes that depend on who asks. */
    private List<Object> unusualContexts() {
        List<Set<String>> answers = List.of(Set.of("isDescending"), Set.of("isAbove"), Set.of("isAbove", "isHoldingItem"),
            Set.of("isHoldingItem"), Set.of("isPlacement"), Set.of("alwaysCollideWithFluid", "canStandOnFluid"));
        Set<String> questions = Set.of("isDescending", "isAbove", "isHoldingItem", "isPlacement", "alwaysCollideWithFluid", "canStandOnFluid");
        List<Object> out = new ArrayList<>();
        for (Set<String> yes : answers) {
            out.add(Proxy.newProxyInstance(context.getClassLoader(), new Class<?>[]{context}, (proxy, method, arguments) -> {
                String name = method.getName();
                if (questions.contains(name)) {
                    return yes.contains(name);
                }
                method.setAccessible(true);
                return invoke(method, neutral, arguments);
            }));
        }
        return out;
    }

    private int fluidRow(Object fluidState) {
        return fluidRows.computeIfAbsent(fluidState, f -> {
            Pack.Table t = pack.table("fluid_state");
            t.uint("fluid", Game.id(game.fluids, call(f, "getType")))
                .uint("amount", asInt(call(f, "getAmount")))
                .bool("source", asBool(call(f, "isSource")))
                .bool("falling", isFalling(f))
                .float32("height", asFloat(call(f, "getOwnHeight")))
                .float32("explosion_resistance", asFloat(call(f, "getExplosionResistance")))
                .bool("random_ticks", asBool(call(f, "isRandomlyTicking")))
                .uint("block_state", game.stateId(call(f, "createLegacyBlock")))
                .end();
            return t.rows - 1;
        });
    }

    private static boolean isFalling(Object fluidState) {
        for (Object property : (Collection<?>) call(fluidState, "getProperties")) {
            if (call(property, "getName").equals("falling")) {
                return asBool(call(fluidState, "getValue", property));
            }
        }
        return hasMethod(fluidState.getClass(), "isFalling", 0) && asBool(call(fluidState, "isFalling"));
    }

    /** Sound sets are registry entries from 26.4 on and constants of a class before; row 0 means none. */
    private int soundRow(Object reference) {
        Object key = reference instanceof Optional<?> o ? o.orElse(null) : reference;
        Pack.Table t = pack.table("block_sound");
        if (t.rows == 0) {
            t.string("name", "").end();
        }
        if (key == null) {
            return 0;
        }
        return soundRows.computeIfAbsent(key, k -> {
            boolean registered = game.keyType.isInstance(k);
            Object set = registered ? call(game.registry("block_sound_set"), "getValueOrThrow", k) : k;
            t.string("name", registered ? Game.keyName(k) : ConstantNames.of(game("world.level.block.SoundType"), k))
                .float32("volume", asFloat(get(set, "volume")))
                .float32("pitch", asFloat(get(set, "pitch")));
            for (String kind : List.of("break", "step", "place", "hit", "fall")) {
                t.uint(kind, game.soundReference(get(set, kind + "Sound")));
            }
            t.end();
            return t.rows - 1;
        });
    }
}
