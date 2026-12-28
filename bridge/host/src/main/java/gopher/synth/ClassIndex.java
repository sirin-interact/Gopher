package gopher.synth;

import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Function;

/** Looks classes up by internal name from their class files, without ever loading or initialising them. */
public final class ClassIndex {
    private final Function<String, byte[]> classFiles;
    private final Map<String, Optional<ClassInfo>> known = new ConcurrentHashMap<>();

    public ClassIndex(Function<String, byte[]> classFilesByBinaryName) {
        classFiles = classFilesByBinaryName;
    }

    /** The class, or null when nothing on the class path has it. */
    public ClassInfo find(String internalName) {
        Optional<ClassInfo> cached = known.get(internalName);
        if (cached == null) {
            byte[] bytes = classFiles.apply(internalName.replace('/', '.'));
            cached = Optional.ofNullable(bytes).map(ClassInfo::parse);
            known.put(internalName, cached);
        }
        return cached.orElse(null);
    }

    public ClassInfo get(String internalName) {
        ClassInfo info = find(internalName);
        if (info == null) {
            throw new IllegalArgumentException("class " + internalName.replace('/', '.') + " is not on the class path");
        }
        return info;
    }

    public boolean isSubtype(String type, String ofType) {
        if (type.equals(ofType) || ofType.equals("java/lang/Object")) {
            return true;
        }
        ClassInfo info = find(type);
        if (info == null) {
            return false;
        }
        if (info.superName() != null && isSubtype(info.superName(), ofType)) {
            return true;
        }
        for (String parent : info.interfaces()) {
            if (isSubtype(parent, ofType)) {
                return true;
            }
        }
        return false;
    }

    /** Method resolution as the JVM does it, or null. */
    public MethodInfo method(String owner, String name, String descriptor) {
        return search(owner, info -> info.methods().get(name + descriptor));
    }

    /** A method with the same name and parameters but any return type, or null. */
    public MethodInfo methodIgnoringReturn(String owner, String name, String parameters) {
        return search(owner, info -> {
            MethodInfo best = null;
            for (MethodInfo candidate : info.methods().values()) {
                boolean matches = candidate.name().equals(name) && candidate.parameters().equals(parameters);
                if (matches && (best == null || best.isBridge())) {
                    best = candidate;
                }
            }
            return best;
        });
    }

    /** A method with the same name whose parameters accept everything that these ones did, or null. */
    public MethodInfo methodAccepting(String owner, String name, String parameters) {
        List<ClassDesc> given = MethodTypeDesc.ofDescriptor(parameters + "V").parameterList();
        return search(owner, info -> {
            for (MethodInfo candidate : info.methods().values()) {
                if (candidate.name().equals(name) && !candidate.isBridge()
                        && accepts(MethodTypeDesc.ofDescriptor(candidate.descriptor()).parameterList(), given)) {
                    return candidate;
                }
            }
            return null;
        });
    }

    private boolean accepts(List<ClassDesc> parameters, List<ClassDesc> given) {
        if (parameters.size() != given.size()) {
            return false;
        }
        for (int i = 0; i < given.size(); i++) {
            String from = given.get(i).descriptorString();
            String to = parameters.get(i).descriptorString();
            boolean widened = to.equals("I") && (from.equals("S") || from.equals("B"));
            boolean general = from.startsWith("L") && to.startsWith("L") && !to.equals("Ljava/lang/Object;")
                    && isSubtype(from.substring(1, from.length() - 1), to.substring(1, to.length() - 1));
            if (!from.equals(to) && !widened && !general) {
                return false;
            }
        }
        return true;
    }

    public boolean hasField(String owner, String name, String descriptor) {
        return Boolean.TRUE.equals(search(owner, info ->
                info.fields().getOrDefault(name, List.of()).contains(descriptor) ? Boolean.TRUE : null));
    }

    /** Descriptor under which the class itself declares the field today, or null. */
    public String fieldType(String owner, String name) {
        ClassInfo info = find(owner);
        return info == null || !info.fields().containsKey(name) ? null : info.fields().get(name).getFirst();
    }

    private <T> T search(String owner, Function<ClassInfo, T> lookup) {
        ClassInfo info = find(owner);
        if (info == null) {
            return null;
        }
        T found = lookup.apply(info);
        if (found == null && info.superName() != null) {
            found = search(info.superName(), lookup);
        }
        for (int i = 0; found == null && i < info.interfaces().size(); i++) {
            found = search(info.interfaces().get(i), lookup);
        }
        return found;
    }
}
