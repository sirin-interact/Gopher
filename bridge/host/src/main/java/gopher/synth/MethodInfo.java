package gopher.synth;

import java.lang.classfile.ClassFile;

/** A method as its class file declares it. */
public record MethodInfo(
        String owner, String name, String descriptor, int flags, boolean nullable, boolean ownerIsInterface) {

    public boolean isAbstract() {
        return (flags & ClassFile.ACC_ABSTRACT) != 0;
    }

    public boolean isStatic() {
        return (flags & ClassFile.ACC_STATIC) != 0;
    }

    public boolean isFinal() {
        return (flags & ClassFile.ACC_FINAL) != 0;
    }

    public boolean isPublic() {
        return (flags & ClassFile.ACC_PUBLIC) != 0;
    }

    public boolean isBridge() {
        return (flags & ClassFile.ACC_BRIDGE) != 0;
    }

    public String signature() {
        return name + descriptor;
    }

    public String parameters() {
        return parameters(descriptor);
    }

    public static String parameters(String descriptor) {
        return descriptor.substring(0, descriptor.indexOf(')') + 1);
    }

    @Override
    public String toString() {
        return owner.replace('/', '.') + "#" + name + descriptor;
    }
}
