package gopher.synth;

import java.lang.invoke.MethodType;

/** The API method a generic body is asked to implement. */
public record MethodRef(String owner, String name, MethodType type) {
    public Class<?> returnType() {
        return type.returnType();
    }

    public int arity() {
        return type.parameterCount();
    }

    @Override
    public String toString() {
        return owner + "#" + name + type.toMethodDescriptorString();
    }
}
