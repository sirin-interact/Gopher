package gopher.synth;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Describes a class to generate. All names are binary names such as org.bukkit.entity.Player. */
public final class ClassSpec {
    private final String name;
    private String superName = "java.lang.Object";
    private final List<String> interfaces = new ArrayList<>();
    private final List<String> traits = new ArrayList<>();
    private final List<String> fallbacks = new ArrayList<>();
    private final Map<String, String> fields = new LinkedHashMap<>();
    private final Map<String, Constant> constants = new LinkedHashMap<>();
    private String genericBody;
    private boolean open;

    record Constant(String typeName, String sourceClass, String sourceMethod) {}

    private ClassSpec(String name) {
        this.name = name;
    }

    public static ClassSpec named(String name) {
        return new ClassSpec(name);
    }

    public ClassSpec extending(String superName) {
        this.superName = superName;
        return this;
    }

    public ClassSpec implementing(String... interfaceNames) {
        interfaces.addAll(List.of(interfaceNames));
        return this;
    }

    /** Classes of public static methods that take the receiver first. Earlier traits win. */
    public ClassSpec traits(String... traitClasses) {
        traits.addAll(List.of(traitClasses));
        return this;
    }

    /** Like traits, but only for abstract methods that the superclass does not implement in any form. */
    public ClassSpec fallbacks(String... traitClasses) {
        fallbacks.addAll(List.of(traitClasses));
        return this;
    }

    /** A class with a static bind(MethodRef) that supplies bodies, or null, for the methods nothing else covers. */
    public ClassSpec genericBody(String bodyClass) {
        genericBody = bodyClass;
        return this;
    }

    /**
     * Declares a field that plugins look up on this very class. The base reaches it through field$name accessors. Of the
     * primitive types only boolean is known.
     */
    public ClassSpec field(String fieldName, String typeName) {
        fields.put(fieldName, typeName);
        return this;
    }

    /** A static field that plugins look up on this very class. Its value comes from a public static method. */
    public ClassSpec constant(String fieldName, String typeName, String sourceClass, String sourceMethod) {
        constants.put(fieldName, new Constant(typeName, sourceClass, sourceMethod));
        return this;
    }

    /** Lets other generated classes extend this one. */
    public ClassSpec open() {
        open = true;
        return this;
    }

    public String name() {
        return name;
    }

    String superName() {
        return superName;
    }

    List<String> interfaces() {
        return interfaces;
    }

    List<String> traits() {
        return traits;
    }

    List<String> fallbacks() {
        return fallbacks;
    }

    Map<String, Constant> constants() {
        return constants;
    }

    Map<String, String> fields() {
        return fields;
    }

    String genericBody() {
        return genericBody;
    }

    boolean isOpen() {
        return open;
    }
}
