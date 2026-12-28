package gopher.command;

import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_String;
import static java.lang.constant.ConstantDescs.CD_void;

import gopher.boot.launch.ApiLoader;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassTransform;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.util.List;

/** Gives the nodes of Brigadier the method that real servers have on top, with which plugins take back their commands. */
public final class RemovableNodes {
    private static final String NODE = "com.mojang.brigadier.tree.CommandNode";
    private static final ClassDesc MAP = ClassDesc.of("java.util.Map");
    private static final List<String> CHILDREN = List.of("children", "literals", "arguments");

    private RemovableNodes() {}

    /** Has to happen before the first use of Brigadier. */
    public static void install(ApiLoader loader) {
        loader.generate(NODE, () -> {
            try (InputStream in = loader.getResourceAsStream(NODE.replace('.', '/') + ".class")) {
                return withRemoval(in.readAllBytes());
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        });
    }

    private static byte[] withRemoval(byte[] classFile) {
        ClassDesc node = ClassDesc.of(NODE);
        ClassFile files = ClassFile.of();
        return files.transformClass(files.parse(classFile), ClassTransform.endHandler(type -> type.withMethodBody(
                "removeCommand", MethodTypeDesc.of(CD_void, CD_String), ClassFile.ACC_PUBLIC, code -> {
                    for (String field : CHILDREN) {
                        code.aload(0).getfield(node, field, MAP).aload(1)
                                .invokeinterface(MAP, "remove", MethodTypeDesc.of(CD_Object, CD_Object)).pop();
                    }
                    code.return_();
                })));
    }
}
