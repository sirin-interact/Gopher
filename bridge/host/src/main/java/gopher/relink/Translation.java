package gopher.relink;

import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import gopher.synth.MethodInfo;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

/** Gives server internals the names that they have here in the classes of a plugin that was built for Spigot. */
public final class Translation {
    private static final String CLASS_SUFFIX = ".class";
    private static final String LAMBDAS = "java/lang/invoke/LambdaMetafactory";
    private static final int STATIC_OR_PRIVATE = 0x0008 | 0x0002;
    private static final int MOST_CONSTANTS = 0xFFFF;

    private final SpigotNames names;
    private final ClassIndex index;
    /** The classes of the plugin that have official ones above them. */
    private final Map<String, Own> own = new HashMap<>();

    /** Fields by name and type, methods by name and parameters, both as Spigot calls them. */
    private record Own(List<String> parents, Set<String> fields, Set<String> methods) {}

    Translation(SpigotNames names, ClassIndex index) {
        this.names = names;
        this.index = index;
    }

    /** For a plugin that has names of Spigot. Null when nobody knows these names. */
    public static Translation of(JarFile plugin, ClassIndex index) throws IOException {
        SpigotNames names = SpigotNames.here();
        if (names == null) {
            return null;
        }
        Translation translation = new Translation(names, index);
        for (JarEntry entry : Collections.list(plugin.entries())) {
            if (!entry.getName().endsWith(CLASS_SUFFIX) || entry.getName().startsWith("META-INF/")) {
                continue;
            }
            try (InputStream in = plugin.getInputStream(entry)) {
                translation.learn(in.readAllBytes());
            } catch (RuntimeException e) {
                continue; // obfuscators leave files that are no classes
            }
        }
        translation.forgetOthers();
        return translation;
    }

    void learn(byte[] classFile) {
        ClassLayout layout = new ClassLayout(classFile);
        List<String> parents = new ArrayList<>();
        for (int parent : layout.parents()) {
            String name = names.renamed(layout.text(parent));
            if (!name.startsWith("java/")) {
                parents.add(name);
            }
        }
        if (parents.isEmpty()) {
            return;
        }
        Set<String> fields = new HashSet<>();
        for (int field : layout.fields) {
            fields.add(layout.text(layout.number(field + ClassLayout.NAME))
                    + names.renamed(layout.text(layout.number(field + ClassLayout.DESCRIPTOR))));
        }
        Set<String> methods = new HashSet<>();
        for (int method : layout.methods) {
            methods.add(layout.text(layout.number(method + ClassLayout.NAME)) + parameters(names.renamed(
                    layout.text(layout.number(method + ClassLayout.DESCRIPTOR)))));
        }
        own.put(layout.text(layout.self()), new Own(parents, fields, methods));
    }

    void forgetOthers() {
        Map<String, Boolean> known = new HashMap<>();
        own.keySet().forEach(type -> isBelowOfficial(type, known, new HashSet<>()));
        own.keySet().removeIf(type -> !known.get(type));
    }

    private boolean isBelowOfficial(String type, Map<String, Boolean> known, Set<String> open) {
        Own info = own.get(type);
        if (info == null || known.containsKey(type)) {
            return info == null ? names.concerns(type) : known.get(type);
        }
        open.add(type);
        info.parents.removeIf(open::contains); // broken plugins have circles
        boolean below = false;
        for (String parent : info.parents) {
            below |= isBelowOfficial(parent, known, open);
        }
        open.remove(type);
        known.put(type, below);
        return below;
    }

    private static String parameters(String descriptor) {
        return descriptor.substring(0, descriptor.indexOf(')') + 1);
    }

    /** The class with the names of today. Untouched when it needs none. */
    public byte[] translate(byte[] classFile) {
        ClassLayout layout = new ClassLayout(classFile);
        if (!names.areIn(classFile) && !refersToOwn(layout)) {
            return classFile;
        }
        Edit edit = new Edit(layout);
        return edit.hasOnlyOurNames() || !edit.finish() ? classFile : edit.write();
    }

    private boolean refersToOwn(ClassLayout layout) {
        for (int i = 1; !own.isEmpty() && i < layout.constants.length - 1; i++) {
            if (layout.kind(i) == ClassLayout.CLASS && own.containsKey(layout.text(layout.nameOf(i)))) {
                return true;
            }
        }
        return false;
    }

    /** What a method is called here that somebody finds in the class, or null. */
    private String method(String owner, String name, String parameters) {
        Own type = own.get(owner);
        if (type == null) {
            return names.inherited(index, owner, name + parameters, true);
        }
        if (type.methods.contains(name + parameters)) {
            String above = overridden(type, name, parameters);
            return above == null ? name : above;
        }
        String found = null;
        for (int i = 0; found == null && i < type.parents.size(); i++) {
            found = method(type.parents.get(i), name, parameters);
        }
        return found;
    }

    private String field(String owner, String name, String type) {
        Own plugins = own.get(owner);
        if (plugins == null) {
            return names.inherited(index, owner, name + type, false);
        }
        if (plugins.fields.contains(name + type)) {
            return name;
        }
        String found = null;
        for (int i = 0; found == null && i < plugins.parents.size(); i++) {
            found = field(plugins.parents.get(i), name, type);
        }
        return found;
    }

    /** What the official method is called here that a method of the plugin overrides, or null. */
    private String overridden(Own type, String name, String parameters) {
        String found = null;
        for (int i = 0; found == null && i < type.parents.size(); i++) {
            Own parent = own.get(type.parents.get(i));
            found = parent == null ? overridden(type.parents.get(i), name, parameters)
                    : overridden(parent, name, parameters);
        }
        return found;
    }

    private String overridden(String type, String name, String parameters) {
        ClassInfo info = names.concerns(type) ? index.find(type) : null;
        if (info == null) {
            return null;
        }
        String now = names.method(type, name + parameters);
        if (now != null && info.methods().values().stream().anyMatch(method ->
                !method.isStatic() && method.name().equals(now) && method.parameters().equals(parameters))) {
            return now;
        }
        String found = info.superName() == null ? null : overridden(info.superName(), name, parameters);
        for (int i = 0; found == null && i < info.interfaces().size(); i++) {
            found = overridden(info.interfaces().get(i), name, parameters);
        }
        return found;
    }

    /** The changes of one class file. Constants stay where they are, new ones come behind them. */
    private final class Edit {
        private final ClassLayout layout;
        private final String[] texts;
        /** Texts that become others. */
        private final boolean[] changed;
        /** The new names with their types, by the number of the constant that refers to them. */
        private final Map<Integer, Integer> references = new HashMap<>();
        /** The numbers of new names, by the place of the method that gets them. */
        private final Map<Integer, Integer> declarations = new HashMap<>();
        private final Map<String, Integer> added = new HashMap<>();
        private final ByteArrayOutputStream more = new ByteArrayOutputStream();
        private int count;
        private boolean spigots;
        private boolean mojangs;
        private boolean any;

        Edit(ClassLayout layout) {
            this.layout = layout;
            count = layout.constants.length - 1;
            texts = new String[count];
            changed = new boolean[count];
            for (int i = 1; i < count; i++) {
                if (layout.kind(i) == ClassLayout.UTF8) {
                    String text = layout.text(i);
                    texts[i] = names.renamed(text, this::note);
                    changed[i] = !texts[i].equals(text);
                    any |= changed[i];
                }
            }
        }

        private void note(String type) {
            spigots |= names.isSpigots(type);
            mojangs |= names.isMojangs(type);
        }

        /** Some plugins have classes for Paper as well, whose names must not be taken for those of Spigot. */
        boolean hasOnlyOurNames() {
            return mojangs && !spigots;
        }

        boolean finish() {
            for (int i = 1; i < texts.length; i++) {
                int kind = layout.kind(i);
                if (kind == ClassLayout.FIELD || kind == ClassLayout.METHOD || kind == ClassLayout.INTERFACE_METHOD) {
                    member(i, kind == ClassLayout.FIELD);
                } else if (kind == ClassLayout.CALL_SITE) {
                    lambda(i);
                }
            }
            Own self = own.get(texts[layout.self()]);
            if (self != null) {
                for (int method : layout.methods) {
                    declaration(self, method);
                }
            }
            return any;
        }

        private int part(int constant, int number) {
            return layout.number(layout.constants[constant] + 1 + 2 * number);
        }

        private void member(int constant, boolean field) {
            String owner = texts[layout.nameOf(part(constant, 0))];
            if (!own.containsKey(owner) && !names.concerns(owner)) {
                return;
            }
            int signature = part(constant, 1);
            String name = texts[part(signature, 0)];
            int type = part(signature, 1);
            refer(constant, name, field ? field(owner, name, texts[type]) : method(owner, name, parameters(texts[type])), type);
        }

        private void refer(int constant, String name, String now, int type) {
            if (now != null && !now.equals(name)) {
                references.put(constant, nameAndType(now, type));
                any = true;
            }
        }

        /** The name of a lambda is that of the method in its interface. */
        private void lambda(int constant) {
            int signature = part(constant, 1);
            String type = texts[part(signature, 1)];
            int from = type.indexOf(")L") + 2;
            if (from < 2) {
                return;
            }
            String owner = type.substring(from, type.length() - 1);
            if (!own.containsKey(owner) && !names.concerns(owner)) {
                return;
            }
            int at = layout.attribute("BootstrapMethods") + 2;
            for (int left = part(constant, 0); left > 0; left--) {
                at += 4 + 2 * layout.number(at + 2);
            }
            int handle = layout.number(at);
            String factory = texts[layout.nameOf(part(layout.number(layout.constants[handle] + 2), 0))];
            if (factory.equals(LAMBDAS)) {
                String name = texts[part(signature, 0)];
                String parameters = parameters(texts[part(layout.number(at + 4), 0)]);
                refer(constant, name, method(owner, name, parameters), part(signature, 1));
            }
        }

        private void declaration(Own self, int method) {
            String name = texts[layout.number(method + ClassLayout.NAME)];
            if (name.startsWith("<") || (layout.number(method) & STATIC_OR_PRIVATE) != 0) {
                return;
            }
            String now = overridden(self, name, parameters(texts[layout.number(method + ClassLayout.DESCRIPTOR)]));
            if (now != null && !now.equals(name)) {
                declarations.put(method + ClassLayout.NAME, text(now));
                any = true;
            }
        }

        private int text(String text) {
            return added.computeIfAbsent(text, ignored -> {
                byte[] bytes = text.getBytes(StandardCharsets.ISO_8859_1);
                more.write(ClassLayout.UTF8);
                number(bytes.length);
                more.writeBytes(bytes);
                return count++;
            });
        }

        private int nameAndType(String name, int type) {
            int text = text(name);
            return added.computeIfAbsent(text + ":" + type, ignored -> {
                more.write(12);
                number(text);
                number(type);
                return count++;
            });
        }

        private void number(int value) {
            more.write(value >> 8);
            more.write(value);
        }

        byte[] write() {
            if (count > MOST_CONSTANTS) {
                throw new IllegalStateException("the class has no room for more names");
            }
            byte[] file = layout.in.array();
            ByteArrayOutputStream result = new ByteArrayOutputStream(file.length + more.size() + 256);
            try (DataOutputStream out = new DataOutputStream(result)) {
                out.write(file, 0, 8);
                out.writeShort(count);
                for (int i = 1; i < texts.length; i++) {
                    int at = layout.constants[i];
                    if (at == 0) {
                        continue;
                    }
                    Integer reference = references.get(i);
                    if (changed[i]) {
                        byte[] bytes = texts[i].getBytes(StandardCharsets.ISO_8859_1);
                        out.writeByte(ClassLayout.UTF8);
                        out.writeShort(bytes.length);
                        out.write(bytes);
                    } else if (reference != null) {
                        out.write(file, at, 3);
                        out.writeShort(reference);
                    } else {
                        out.write(file, at, size(i));
                    }
                }
                more.writeTo(out);
                byte[] rest = Arrays.copyOfRange(file, layout.end(), file.length);
                declarations.forEach((at, name) -> {
                    rest[at - layout.end()] = (byte) (name >> 8);
                    rest[at - layout.end() + 1] = (byte) (int) name;
                });
                out.write(rest);
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
            return result.toByteArray();
        }

        private int size(int constant) {
            int next = constant + 1;
            while (layout.constants[next] == 0) {
                next++;
            }
            return layout.constants[next] - layout.constants[constant];
        }
    }
}
