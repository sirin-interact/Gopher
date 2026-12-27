package gopher.synth;

import java.lang.classfile.Annotation;
import java.lang.classfile.Attribute;
import java.lang.classfile.Attributes;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.MethodModel;
import java.lang.classfile.TypeAnnotation;
import java.lang.classfile.attribute.RuntimeInvisibleAnnotationsAttribute;
import java.lang.classfile.attribute.RuntimeInvisibleTypeAnnotationsAttribute;
import java.lang.classfile.attribute.RuntimeVisibleAnnotationsAttribute;
import java.lang.classfile.attribute.RuntimeVisibleTypeAnnotationsAttribute;
import java.lang.classfile.constantpool.ClassEntry;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** What generator and relinker need to know about a class. Private methods and initialisers are left out. */
public record ClassInfo(
        String name,
        String superName,
        List<String> interfaces,
        int flags,
        boolean sealed,
        Map<String, MethodInfo> methods,
        List<String> constructors,
        Map<String, List<String>> fields) {

    private static final ClassFile PARSER = ClassFile.of(ClassFile.DebugElementsOption.DROP_DEBUG);

    public static ClassInfo parse(byte[] classFile) {
        ClassModel model = PARSER.parse(classFile);
        String name = model.thisClass().asInternalName();
        int flags = model.flags().flagsMask();
        boolean isInterface = (flags & ClassFile.ACC_INTERFACE) != 0;
        Map<String, MethodInfo> methods = new LinkedHashMap<>();
        List<String> constructors = new ArrayList<>();
        for (MethodModel method : model.methods()) {
            String methodName = method.methodName().stringValue();
            String descriptor = method.methodType().stringValue();
            int methodFlags = method.flags().flagsMask();
            if ((methodFlags & ClassFile.ACC_PRIVATE) != 0 || methodName.equals("<clinit>")) {
                continue;
            }
            if (methodName.equals("<init>")) {
                constructors.add(descriptor);
                continue;
            }
            methods.put(methodName + descriptor,
                    new MethodInfo(name, methodName, descriptor, methodFlags, returnsNull(method), isInterface));
        }
        Map<String, List<String>> fields = new HashMap<>();
        model.fields().forEach(field -> fields
                .computeIfAbsent(field.fieldName().stringValue(), ignored -> new ArrayList<>(1))
                .add(field.fieldType().stringValue()));
        return new ClassInfo(name,
                model.superclass().map(ClassEntry::asInternalName).orElse(null),
                model.interfaces().stream().map(ClassEntry::asInternalName).toList(),
                flags, model.findAttribute(Attributes.permittedSubclasses()).isPresent(),
                methods, constructors, fields);
    }

    public boolean isInterface() {
        return (flags & ClassFile.ACC_INTERFACE) != 0;
    }

    public boolean isAbstract() {
        return (flags & ClassFile.ACC_ABSTRACT) != 0;
    }

    private static boolean returnsNull(MethodModel method) {
        for (Attribute<?> attribute : method.attributes()) {
            boolean nullable = switch (attribute) {
                case RuntimeInvisibleAnnotationsAttribute a -> a.annotations().stream().anyMatch(ClassInfo::isNullable);
                case RuntimeVisibleAnnotationsAttribute a -> a.annotations().stream().anyMatch(ClassInfo::isNullable);
                case RuntimeVisibleTypeAnnotationsAttribute a -> anyOnReturnType(a.annotations());
                case RuntimeInvisibleTypeAnnotationsAttribute a -> anyOnReturnType(a.annotations());
                default -> false;
            };
            if (nullable) {
                return true;
            }
        }
        return false;
    }

    private static boolean anyOnReturnType(List<TypeAnnotation> annotations) {
        for (TypeAnnotation annotation : annotations) {
            boolean onReturn = annotation.targetInfo().targetType() == TypeAnnotation.TargetType.METHOD_RETURN;
            boolean onTypeArgument = annotation.targetPath().stream()
                    .anyMatch(step -> step.typePathKind() == TypeAnnotation.TypePathComponent.Kind.TYPE_ARGUMENT);
            if (onReturn && !onTypeArgument && isNullable(annotation.annotation())) {
                return true;
            }
        }
        return false;
    }

    private static boolean isNullable(Annotation annotation) {
        return annotation.className().stringValue().endsWith("/Nullable;");
    }
}
