package gopher.value;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import java.lang.annotation.Annotation;
import java.lang.classfile.AnnotationElement;
import java.lang.classfile.AnnotationValue;
import java.lang.classfile.ClassFile;
import java.lang.classfile.attribute.RuntimeVisibleAnnotationsAttribute;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import org.bukkit.configuration.serialization.ConfigurationSerializable;
import org.bukkit.configuration.serialization.DelegateDeserialization;
import org.bukkit.configuration.serialization.SerializableAs;

/** Gives generated classes the name under which configuration files store them. Annotations are not inherited. */
public final class AliasedClasses {
    private AliasedClasses() {}

    /**
     * Values of this class are stored as those of another class. Plugins look for the fields in the class itself. The method
     * leftInField takes out what they have left in the first one.
     */
    public static void delegate(HostContext context, ClassSpec spec, String leaf,
            Class<? extends ConfigurationSerializable> to, String... fields) {
        register(context, spec, leaf, DelegateDeserialization.class, AnnotationValue.ofClass(describe(to)), fields);
    }

    public static void alias(HostContext context, ClassSpec spec, String leaf, String alias) {
        register(context, spec, leaf, SerializableAs.class, AnnotationValue.ofString(alias));
    }

    private static void register(HostContext context, ClassSpec spec, String leaf,
            Class<? extends Annotation> annotation, AnnotationValue value, String... fields) {
        ClassDesc base = ClassDesc.of(context.synthesizer().register(spec.open()));
        ClassDesc type = describe(annotation);
        context.loader().generate(leaf, () -> ClassFile.of().build(ClassDesc.of(leaf), builder -> {
            for (String field : fields) {
                builder.withField(field, ConstantDescs.CD_Object, ClassFile.ACC_PRIVATE);
            }
            if (fields.length > 0) {
                builder.withMethodBody("leftInField", MethodTypeDesc.of(ConstantDescs.CD_Object), ClassFile.ACC_PROTECTED, code -> code
                        .aload(0).getfield(ClassDesc.of(leaf), fields[0], ConstantDescs.CD_Object)
                        .aload(0).aconst_null().putfield(ClassDesc.of(leaf), fields[0], ConstantDescs.CD_Object).areturn());
            }
            builder.withVersion(ClassFile.JAVA_21_VERSION, 0)
                    .withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER)
                    .withSuperclass(base)
                    .with(RuntimeVisibleAnnotationsAttribute.of(java.lang.classfile.Annotation.of(type,
                            AnnotationElement.of("value", value))))
                    .withMethodBody(ConstantDescs.INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_PUBLIC, code -> code
                            .aload(0).invokespecial(base, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void).return_());
        }));
    }

    private static ClassDesc describe(Class<?> type) {
        return type.describeConstable().orElseThrow();
    }
}
