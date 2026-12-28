package gopher.value;

import gopher.boot.launch.ApiLoader;
import java.lang.classfile.Attributes;
import java.lang.classfile.ClassFile;
import java.lang.classfile.FieldModel;
import java.lang.classfile.Signature;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;

/** Facts that the API states in the generic types of its constants and nowhere else. */
public final class ApiSignatures {
    private ApiSignatures() {}

    /** For a field such as Typed&lt;Stairs&gt; OAK_STAIRS, maps oak_stairs to the class name of Stairs. */
    public static Map<String, String> typeArguments(ApiLoader loader, String className) {
        Map<String, String> types = new HashMap<>();
        for (FieldModel field : ClassFile.of().parse(loader.classFile(className)).fields()) {
            field.findAttribute(Attributes.signature()).ifPresent(attribute -> {
                if (attribute.asTypeSignature() instanceof Signature.ClassTypeSig type
                        && !type.typeArgs().isEmpty()
                        && type.typeArgs().getFirst() instanceof Signature.TypeArg.Bounded argument
                        && argument.boundType() instanceof Signature.ClassTypeSig element) {
                    types.put(field.fieldName().stringValue().toLowerCase(Locale.ROOT),
                            element.className().replace('/', '.'));
                }
            });
        }
        return types;
    }
}
