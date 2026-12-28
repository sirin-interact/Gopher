package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static java.lang.constant.ConstantDescs.CD_boolean;
import static java.lang.constant.ConstantDescs.CD_void;
import static java.lang.constant.ConstantDescs.INIT_NAME;

import java.lang.classfile.ClassBuilder;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;
import java.nio.file.Path;
import java.util.concurrent.CompletableFuture;
import java.util.function.Supplier;

/** A chunk storage of the game that asks a {@link Source} first. The game has no interface for this, so the class is made at run time. */
final class Storage {
    private static final ClassDesc WORKER = ClassDesc.of("net.minecraft.world.level.chunk.storage.IOWorker");
    private static final ClassDesc MADE = ClassDesc.of("net.minecraft.world.level.chunk.storage.GopherStorage");
    private static final ClassDesc INFO = ClassDesc.of("net.minecraft.world.level.chunk.storage.RegionStorageInfo");
    private static final ClassDesc POSITION = ClassDesc.of("net.minecraft.world.level.ChunkPos");
    private static final ClassDesc VISITOR = ClassDesc.of("net.minecraft.nbt.StreamTagVisitor");
    private static final ClassDesc FUTURE = ClassDesc.of(CompletableFuture.class.getName());
    private static final ClassDesc SUPPLIER = ClassDesc.of(Supplier.class.getName());
    private static final ClassDesc PATH = ClassDesc.of(Path.class.getName());
    private static final ClassDesc SOURCE = ClassDesc.of(Source.class.getName());
    private static final ClassDesc OBJECT = ClassDesc.of(Object.class.getName());

    private static Class<?> made;

    private Storage() {
    }

    static synchronized Object create(Object info, Path folder, Source source) {
        if (made == null) {
            Class<?> worker = game("world.level.chunk.storage.IOWorker");
            try {
                made = MethodHandles.privateLookupIn(worker, MethodHandles.lookup()).defineClass(code());
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        return construct(made, info, folder, false, source);
    }

    /** Asks the game's own storage. */
    @SuppressWarnings("unchecked")
    static CompletableFuture<Object> own(Object storage, String method, Object... arguments) {
        return (CompletableFuture<Object>) call(storage, "own" + method, arguments);
    }

    static Object infoOf(Object worker) {
        return get(get(worker, "storage"), "info");
    }

    private static byte[] code() {
        return ClassFile.of().build(MADE, c -> {
            c.withSuperclass(WORKER).withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_FINAL);
            c.withField("source", SOURCE, ClassFile.ACC_PRIVATE | ClassFile.ACC_FINAL);
            c.withMethodBody(INIT_NAME, MethodTypeDesc.of(CD_void, INFO, PATH, CD_boolean, SOURCE), ClassFile.ACC_PUBLIC, b -> b
                .aload(0).aload(4).putfield(MADE, "source", SOURCE)
                .aload(0).aload(1).aload(2).iload(3).invokespecial(WORKER, INIT_NAME, MethodTypeDesc.of(CD_void, INFO, PATH, CD_boolean))
                .return_());
            divert(c, "loadAsync", "load", POSITION);
            divert(c, "scanChunk", "scan", POSITION, VISITOR);
            divert(c, "store", "store", POSITION, SUPPLIER);
        });
    }

    /** Overrides a method with a call of the source and keeps what it did under another name. */
    private static void divert(ClassBuilder c, String method, String to, ClassDesc... parameters) {
        MethodTypeDesc type = MethodTypeDesc.of(FUTURE, parameters);
        ClassDesc[] passed = new ClassDesc[parameters.length + 1];
        for (int i = 0; i < passed.length; i++) {
            passed[i] = i > 0 && parameters[i - 1].equals(SUPPLIER) ? SUPPLIER : OBJECT;
        }
        c.withMethodBody(method, type, ClassFile.ACC_PUBLIC, b -> {
            b.aload(0).getfield(MADE, "source", SOURCE);
            for (int i = 0; i <= parameters.length; i++) {
                b.aload(i);
            }
            b.invokeinterface(SOURCE, to, MethodTypeDesc.of(FUTURE, passed)).areturn();
        });
        c.withMethodBody("own" + method, type, ClassFile.ACC_PUBLIC, b -> {
            for (int i = 0; i <= parameters.length; i++) {
                b.aload(i);
            }
            b.invokespecial(WORKER, method, type).areturn();
        });
    }
}
