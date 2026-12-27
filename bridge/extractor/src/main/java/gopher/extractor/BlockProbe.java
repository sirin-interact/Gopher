package gopher.extractor;

import static gopher.extractor.Reflect.GAME;
import static gopher.extractor.Reflect.allocate;
import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.hasMethod;
import static gopher.extractor.Reflect.set;
import static java.lang.classfile.ClassFile.ACC_PUBLIC;
import static java.lang.classfile.ClassFile.ACC_SUPER;
import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_boolean;
import static java.lang.constant.ConstantDescs.CD_double;
import static java.lang.constant.ConstantDescs.CD_float;

import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;

/** A two-block world and an entity that records how it lands. Both classes are generated at run time. */
final class BlockProbe {
    private static final ClassDesc SELF = ClassDesc.of(BlockProbe.class.getName());

    private static Object ground;
    private static Object above;
    private static double fallDistance;
    private static float damageMultiplier;

    final Object level;
    private final Object entity;
    private final Object origin;

    record Landing(float bounce, float distanceReduction, float damageMultiplier) {
    }

    BlockProbe(Game game) {
        origin = game.origin;
        level = allocate(define(levelClass()));
        set(level, "isClientSide", true);
        set(level, "damageSources", construct(game("world.damagesource.DamageSources"), game.access));
        set(level, "random", Game.newRandom());
        entity = allocate(define(entityClass()));
        set(entity, "level", level);
    }

    static void place(Object groundState, Object aboveState) {
        ground = groundState;
        above = aboveState;
    }

    /** Called by the generated level. */
    static Object stateAt(Object position) {
        return asInt(call(position, "getY")) == 0 ? ground : above;
    }

    /** Called by the generated entity. */
    static boolean recordFall(double distance, float multiplier) {
        fallDistance = distance;
        damageMultiplier = multiplier;
        return false;
    }

    Landing land(Object block, Object state) {
        double height = 10;
        recordFall(height, -1);
        call(block, "fallOn", level, state, origin, entity, height);
        float reduction = (float) (1 - fallDistance / height);
        return new Landing(bounce(block), reduction, damageMultiplier < 0 ? 1 : damageMultiplier);
    }

    private float bounce(Object block) {
        if (hasMethod(block.getClass(), "getBounceRestitution", 0)) {
            return asFloat(call(block, "getBounceRestitution"));
        }
        set(entity, "deltaMovement", construct(game("world.phys.Vec3"), 0d, -1d, 0d));
        call(block, "updateEntityMovementAfterFallOn", level, entity);
        double up = asDouble(get(get(entity, "deltaMovement"), "y"));
        return up > 0 ? (float) up : 0;
    }

    private static Class<?> define(byte[] classFile) {
        try {
            return MethodHandles.lookup().defineClass(classFile);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    private static byte[] levelClass() {
        ClassDesc state = ClassDesc.of(GAME + "world.level.block.state.BlockState");
        ClassDesc position = ClassDesc.of(GAME + "core.BlockPos");
        return ClassFile.of().build(SELF.nested("Level"), type -> type
            .withFlags(ACC_PUBLIC | ACC_SUPER)
            .withSuperclass(ClassDesc.of(GAME + "world.level.Level"))
            .withMethodBody("getBlockState", MethodTypeDesc.of(state, position), ACC_PUBLIC, code -> code
                .aload(1)
                .invokestatic(SELF, "stateAt", MethodTypeDesc.of(CD_Object, CD_Object))
                .checkcast(state)
                .areturn()));
    }

    private static byte[] entityClass() {
        ClassDesc damage = ClassDesc.of(GAME + "world.damagesource.DamageSource");
        return ClassFile.of().build(SELF.nested("Entity"), type -> type
            .withFlags(ACC_PUBLIC | ACC_SUPER)
            .withSuperclass(ClassDesc.of(GAME + "world.entity.LivingEntity"))
            .withMethodBody("causeFallDamage", MethodTypeDesc.of(CD_boolean, CD_double, CD_float, damage), ACC_PUBLIC, code -> code
                .dload(1)
                .fload(3)
                .invokestatic(SELF, "recordFall", MethodTypeDesc.of(CD_boolean, CD_double, CD_float))
                .ireturn())
            .withMethodBody("isSuppressingBounce", MethodTypeDesc.of(CD_boolean), ACC_PUBLIC, code -> code.iconst_0().ireturn())
            .withMethodBody("isSilent", MethodTypeDesc.of(CD_boolean), ACC_PUBLIC, code -> code.iconst_1().ireturn()));
    }
}
