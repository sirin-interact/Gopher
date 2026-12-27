package gopher.extractor;

import static gopher.extractor.Reflect.simpleName;

import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.CodeElement;
import java.lang.classfile.MethodModel;
import java.lang.classfile.Opcode;
import java.lang.classfile.instruction.BranchInstruction;
import java.lang.classfile.instruction.FieldInstruction;
import java.lang.classfile.instruction.InvokeDynamicInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.classfile.instruction.LookupSwitchInstruction;
import java.lang.classfile.instruction.TableSwitchInstruction;
import java.lang.constant.ConstantDesc;
import java.lang.constant.DirectMethodHandleDesc;
import java.lang.reflect.AccessFlag;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;

/** Summarises hand-written encoders: which buffer methods and codecs their bytecode calls, in order. */
final class WriterCode {
    private static final String BUFFER_ARGUMENT = "ByteBuf;";
    /** Variable-length numbers and strings, named instead of repeated. */
    private static final Set<String> PRIMITIVE_WRITERS = Set.of("VarInt", "VarLong", "Utf8String");

    private record Key(String owner, String name, String descriptor) {
    }

    private final LayoutReader layouts;
    private final Map<String, ClassModel> models = new HashMap<>();
    private final Map<Key, String> finished = new HashMap<>();
    private final Set<Key> open = new HashSet<>();

    WriterCode(LayoutReader layouts) {
        this.layouts = layouts;
    }

    String allOf(Class<?> owner) {
        List<String> parts = new ArrayList<>();
        ClassModel model = model(owner.getName().replace('.', '/'));
        for (MethodModel method : model.methods()) {
            if (isWriter(method)) {
                parts.add(summary(model, method));
            } else if (method.methodName().equalsString("<clinit>")) {
                addForeignWriters(model, method, parts);
            }
        }
        Class<?>[] nested = owner.getDeclaredClasses();
        Arrays.sort(nested, Comparator.comparing(Class::getName));
        for (Class<?> type : nested) {
            String text = allOf(type);
            if (!text.equals("code[]")) {
                parts.add(text);
            }
        }
        return "code" + parts;
    }

    /** Codecs built from method references keep no trace in the class that declares them, except in its initialiser. */
    private void addForeignWriters(ClassModel owner, MethodModel initializer, List<String> out) {
        String self = owner.thisClass().asInternalName();
        for (CodeElement element : initializer.code().orElseThrow()) {
            if (element instanceof InvokeDynamicInstruction lambda) {
                addLambda(lambda, target -> !target.equals(self), out);
            }
        }
    }

    private static boolean isWriter(MethodModel method) {
        String descriptor = method.methodType().stringValue();
        return descriptor.endsWith(")V")
            && descriptor.contains(BUFFER_ARGUMENT)
            && !method.methodName().equalsString("<init>")
            && !method.flags().has(AccessFlag.BRIDGE)
            && method.code().isPresent();
    }

    private ClassModel model(String internalName) {
        return models.computeIfAbsent(internalName, name -> {
            try (InputStream in = ClassLoader.getSystemResourceAsStream(name + ".class")) {
                if (in == null) {
                    throw new Reflect.Missing("class file " + name);
                }
                return ClassFile.of().parse(in.readAllBytes());
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        });
    }

    private String summary(ClassModel owner, MethodModel method) {
        Key key = new Key(owner.thisClass().asInternalName(), method.methodName().stringValue(), method.methodType().stringValue());
        String known = finished.get(key);
        if (known != null) {
            return known;
        }
        if (!open.add(key)) {
            return layouts.cut();
        }
        int cutsBefore = layouts.cuts();
        try {
            String text = "(" + String.join(" ", calls(method)) + ")";
            if (layouts.cuts() == cutsBefore) {
                finished.put(key, text);
            }
            return text;
        } finally {
            open.remove(key);
        }
    }

    private List<String> calls(MethodModel method) {
        List<String> out = new ArrayList<>();
        String codec = null;
        for (CodeElement element : method.code().orElseThrow()) {
            switch (element) {
                case FieldInstruction field when field.opcode() == Opcode.GETSTATIC && field.type().stringValue().contains("StreamCodec") ->
                    codec = layouts.describe(Reflect.getStatic(type(field.owner().asInternalName()), field.name().stringValue()));
                case BranchInstruction branch -> out.add(branch.opcode() == Opcode.GOTO || branch.opcode() == Opcode.GOTO_W ? "goto" : "if");
                case TableSwitchInstruction choice -> out.add("switch" + choice.cases().size());
                case LookupSwitchInstruction choice -> out.add("switch" + choice.cases().size());
                case InvokeDynamicInstruction lambda -> addLambda(lambda, owner -> true, out);
                case InvokeInstruction call when call.name().equalsString("encode") -> {
                    out.add("encode(" + (codec == null ? "unknown" : codec) + ")");
                    codec = null;
                }
                case InvokeInstruction call when returnsCodec(call) ->
                    codec = codec == null ? call.name().stringValue() : codec + "." + call.name().stringValue();
                case InvokeInstruction call ->
                    addWriter(call.owner().asInternalName(), call.name().stringValue(), call.type().stringValue(), out);
                default -> {
                }
            }
        }
        return out;
    }

    private static boolean returnsCodec(InvokeInstruction call) {
        String descriptor = call.type().stringValue();
        return descriptor.endsWith("/StreamCodec;") || descriptor.endsWith("/StreamCodec$CodecOperation;");
    }

    private void addLambda(InvokeDynamicInstruction lambda, Predicate<String> ownerFilter, List<String> out) {
        for (ConstantDesc argument : lambda.bootstrapArgs()) {
            if (argument instanceof DirectMethodHandleDesc target) {
                String owner = target.owner().descriptorString().replaceAll("^L|;$", "");
                if (ownerFilter.test(owner)) {
                    addWriter(owner, target.methodName(), target.lookupDescriptor(), out);
                }
            }
        }
    }

    private void addWriter(String owner, String name, String descriptor, List<String> out) {
        String simple = owner.substring(owner.lastIndexOf('/') + 1);
        if (simple.endsWith("ByteBuf")) {
            if (name.startsWith("write")) {
                out.add(name);
            }
            return;
        }
        if (!descriptor.contains(BUFFER_ARGUMENT) || !descriptor.endsWith(")V")) {
            return;
        }
        if (PRIMITIVE_WRITERS.contains(simple)) {
            out.add(simple);
        } else if (owner.startsWith("net/minecraft/")) {
            out.add(inherited(owner, name, descriptor));
        }
    }

    private String inherited(String owner, String name, String descriptor) {
        for (Class<?> type = type(owner); type != null && type.getName().startsWith(Reflect.GAME); type = type.getSuperclass()) {
            ClassModel model = model(type.getName().replace('.', '/'));
            for (MethodModel method : model.methods()) {
                if (method.methodName().equalsString(name) && method.methodType().equalsString(descriptor) && method.code().isPresent()) {
                    return summary(model, method);
                }
            }
        }
        return simpleName(type(owner)) + "." + name;
    }

    private static Class<?> type(String internalName) {
        return Reflect.external(internalName.replace('/', '.'));
    }
}
