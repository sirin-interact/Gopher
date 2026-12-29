package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_void;
import static java.lang.constant.ConstantDescs.INIT_NAME;

import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;
import java.util.function.BiConsumer;
import java.util.function.Consumer;
import java.util.stream.Stream;

/** Makes the first step of a feature, which leaves its place as it is and starts its random numbers from another seed. */
final class Sower {
    private static final String STEP = "world.level.levelgen.placement.PlacementModifier";

    private static Class<?> made;

    private Sower() {
    }

    static Object create(long seed, int index, int step) {
        BiConsumer<Object, Object> sow = (random, at) -> {
            Object land = call(random, "setDecorationSeed", seed, call(at, "getX"), call(at, "getZ"));
            call(random, "setFeatureSeed", land, index, step);
        };
        Class<?> type = game(STEP);
        if (!type.isInterface()) {
            return construct(ofClass(type), sow);
        }
        return Reflect.implement(type, arguments -> {
            if (arguments == null) {
                return null;
            }
            if (arguments.length == 1) { // the columns that it can reach
                return arguments[0];
            }
            sow.accept(arguments[1], arguments[2]);
            @SuppressWarnings("unchecked")
            Consumer<Object> next = (Consumer<Object>) arguments[3];
            next.accept(arguments[2]);
            return null;
        });
    }

    private static synchronized Class<?> ofClass(Class<?> parent) {
        if (made == null) {
            try {
                made = MethodHandles.privateLookupIn(parent, MethodHandles.lookup()).defineClass(code(parent));
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        return made;
    }

    private static byte[] code(Class<?> parent) {
        ClassDesc above = ClassDesc.of(parent.getName());
        ClassDesc own = ClassDesc.of(parent.getPackageName() + ".GopherSower");
        ClassDesc sow = ClassDesc.of(BiConsumer.class.getName());
        ClassDesc stream = ClassDesc.of(Stream.class.getName());
        ClassDesc context = ClassDesc.of(game("world.level.levelgen.placement.PlacementContext").getName());
        ClassDesc random = ClassDesc.of(game("util.RandomSource").getName());
        ClassDesc place = ClassDesc.of(game("core.BlockPos").getName());
        ClassDesc type = ClassDesc.of(game("world.level.levelgen.placement.PlacementModifierType").getName());
        return ClassFile.of().build(own, c -> {
            c.withSuperclass(above).withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_FINAL);
            c.withField("sow", sow, ClassFile.ACC_PRIVATE | ClassFile.ACC_FINAL);
            c.withMethodBody(INIT_NAME, MethodTypeDesc.of(CD_void, sow), ClassFile.ACC_PUBLIC, b -> b
                .aload(0).aload(1).putfield(own, "sow", sow)
                .aload(0).invokespecial(above, INIT_NAME, MethodTypeDesc.of(CD_void))
                .return_());
            c.withMethodBody("getPositions", MethodTypeDesc.of(stream, context, random, place), ClassFile.ACC_PUBLIC, b -> b
                .aload(0).getfield(own, "sow", sow).aload(2).aload(3)
                .invokeinterface(sow, "accept", MethodTypeDesc.of(CD_void, CD_Object, CD_Object))
                .aload(3).invokestatic(stream, "of", MethodTypeDesc.of(stream, CD_Object), true)
                .areturn());
            c.withMethodBody("type", MethodTypeDesc.of(type), ClassFile.ACC_PUBLIC, b -> b.aconst_null().areturn());
        });
    }
}
