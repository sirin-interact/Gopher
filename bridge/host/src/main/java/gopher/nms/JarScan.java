package gopher.nms;

import gopher.relink.Relinker;
import gopher.relink.SpigotNames;
import gopher.relink.Translation;
import gopher.synth.ClassIndex;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.lang.constant.ConstantDescs;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;

/**
 * A quick look at a plugin jar before any class of the API exists. It only finds out whether the plugin links to classes
 * of the official server or looks for them by name, and which of their methods it calls.
 */
final class JarScan {
    private static final Pattern NAME = Pattern.compile("(?m)^name:\\s*['\"]?([^'\"#\\r\\n]*?)['\"]?\\s*(?:#.*)?$");
    /** The same in a description that is written as JSON, which YAML allows. */
    private static final Pattern JSON_NAME = Pattern.compile("\"name\"\\s*:\\s*\"([^\"]*)\"");
    private static final String CLASS = ".class";
    private static final String INTERNALS = "net/minecraft/";
    /** Comes with the official server, too. */
    private static final String ACCOUNTS = "com/mojang/authlib/";
    private static final String CRAFT_ENTITY = "org/bukkit/craftbukkit/entity/Craft";
    private static final String CRAFT = "org/bukkit/craftbukkit/";
    private static final String JAVA = "java/";
    private static final String API = "org/bukkit/";
    /** How the constructors begin that take the official entity. */
    private static final String VIEW = "(L" + CRAFT + "CraftServer;L" + INTERNALS;
    /** The class behind item meta. Builders of items look it up by this part of its name. */
    private static final String CRAFT_META = "CraftMeta";
    /** What plugins look up by name while they run. */
    private static final String NAMED = "net.minecraft";
    /** Folders of libraries that look for internals but work without. Many plugins bring them along. */
    private static final List<String> EASY_GOING =
            List.of("/adventure/platform/bukkit/", "/cloud/bukkit/", "/commodore/", "/xseries/reflection/", "/reflectionremapper/");
    /** Whoever uses this class himself cannot do without, because it looks for a player when it is loaded. */
    private static final String LIBRARY_OF_NAMES = "/xseries/reflection/XReflection";
    private static final String LIBRARY_AROUND = "/xseries/";
    /** A library that links to internals. Plugins may fetch it when they are loaded, which is too late to look into it. */
    private static final String COMMAND_LIBRARY = "dev/jorel/commandapi/";
    /** The groups of others, as programs name them that fetch their libraries themselves. */
    private static final Set<String> CURIOUS_LIBRARIES = Set.of("com.github.retrooper", "com.github.cryptomorin", "fr.skytasul");
    /** A class of another one, which finds the argument types of the game by name. */
    private static final String ARGUMENT_LIBRARY = "commands/bukkit/BukkitLamp";

    final String plugin;
    /** Name and descriptor of each method that is called on an official class, and of each field that is used there. */
    final Set<String> calls = new HashSet<>();
    /** The descriptors with which the plugin calls getHandle, by the class behind the kind of entity. */
    final Map<String, Set<String>> handles = new HashMap<>();
    /** The descriptors of the constructors that subclasses in the plugin call, by the class behind the kind of entity. */
    final Map<String, Set<String>> views = new HashMap<>();
    /** The classes of the plugin with others than Object above them. */
    private final Map<String, Child> children = new HashMap<>();
    /** What the classes of the plugin use of other ones that may be such children, by the owner. */
    private final Map<String, Set<String>> uses = new HashMap<>();
    private final Path file;
    private boolean linked;
    /** Whether it looks internals up by their names. */
    private boolean looking;
    /** Whether it names internals like Spigot does. */
    private boolean foreign;

    private record Child(String parent, Set<String> declared) {}

    /** Reads only the name. */
    private JarScan(Path file, JarFile jar) throws IOException {
        this.file = file;
        plugin = name(jar);
    }

    static JarScan of(Path file, InternalsList known) throws IOException {
        try (JarFile jar = new JarFile(file.toFile(), false)) {
            JarScan scan = new JarScan(file, jar);
            if (known.mayNeedInternals(scan.plugin)) {
                scan.readClasses(jar, null);
                scan.foreign = scan.linked && SpigotNames.concern(jar);
            }
            return scan;
        }
    }

    /** Whether any class names an official one, be it only in the type of a method. */
    boolean isLinked() {
        return linked;
    }

    /** Whether it wants internals in any way. */
    boolean isCurious() {
        return linked || looking;
    }

    /** Finds the calls of a foreign plugin once more under the names that the methods have here. */
    void translate(ClassIndex official) {
        try (JarFile jar = new JarFile(file.toFile(), false)) {
            Translation translation = Translation.of(jar, official);
            if (translation != null) {
                calls.clear();
                handles.clear();
                views.clear();
                readClasses(jar, translation);
            }
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + file, e);
        }
    }

    boolean isForeign() {
        return foreign;
    }

    private static String name(JarFile jar) throws IOException {
        for (String descriptor : new String[] {"paper-plugin.yml", "plugin.yml"}) {
            JarEntry entry = jar.getJarEntry(descriptor);
            if (entry != null) {
                try (InputStream in = jar.getInputStream(entry)) {
                    String text = new String(in.readAllBytes(), StandardCharsets.UTF_8);
                    Matcher name = (text.stripLeading().startsWith("{") ? JSON_NAME : NAME).matcher(text);
                    if (name.find()) {
                        return name.group(1).replace(' ', '_');
                    }
                }
            }
        }
        return "";
    }

    private void readClasses(JarFile jar, Translation translation) throws IOException {
        for (JarEntry entry : Collections.list(jar.entries())) {
            boolean isJar = isJar(entry.getName());
            if (isJar || entry.getName().endsWith(CLASS)) {
                try (InputStream in = jar.getInputStream(entry)) {
                    if (isJar) {
                        readInnerClasses(in);
                    } else {
                        read(in.readAllBytes(), translation);
                    }
                }
            }
        }
        if (linked) {
            uses.forEach(this::addInherited);
        }
        children.clear();
        uses.clear();
    }

    /** A class may also call what another class of the plugin has from an official one above it. */
    private void addInherited(String owner, Set<String> members) {
        Set<String> seen = new HashSet<>(); // broken plugins have circles
        String type = owner;
        for (Child child = children.get(type); child != null && seen.add(type); child = children.get(type)) {
            members.removeAll(child.declared);
            type = child.parent;
        }
        if (type.startsWith(INTERNALS)) {
            calls.addAll(members);
        }
    }

    /** Some plugins carry their real self as a jar, which they load on their own. */
    private void readInnerClasses(InputStream jar) throws IOException {
        ZipInputStream in = new ZipInputStream(jar);
        for (ZipEntry entry = in.getNextEntry(); entry != null; entry = in.getNextEntry()) {
            if (entry.getName().endsWith(CLASS)) {
                read(in.readAllBytes(), null);
            }
        }
    }

    private static boolean isJar(String name) {
        return name.endsWith(".jar") || name.endsWith(".jarinjar");
    }

    private void read(byte[] classFile, Translation translation) {
        try {
            read(ByteBuffer.wrap(translation == null ? classFile : translation.translate(classFile)));
        } catch (RuntimeException e) {
            return; // obfuscators leave files that are no classes
        }
    }

    private void read(ByteBuffer in) {
        int[] offsets = ConstantOffsets.of(in);
        int self = offsets[offsets.length - 1] + 2;
        String parent = text(in, offsets, offset(in, offsets, self + 2) + 1);
        boolean isChild = !parent.equals("java/lang/Object");
        Set<String> inherited = new HashSet<>();
        for (int i = 1; i < offsets.length; i++) {
            int at = offsets[i];
            if (at == 0) {
                continue;
            }
            switch (in.get(at)) {
                case 1 -> {
                    String text = ConstantOffsets.text(in, at);
                    looking |= text.endsWith(ARGUMENT_LIBRARY);
                    linked |= text.contains(INTERNALS) || text.contains(ACCOUNTS) || text.contains(CRAFT) || text.contains(CRAFT_META)
                            || text.contains(COMMAND_LIBRARY);
                }
                case 7 -> looking |= text(in, offsets, at + 1).endsWith(LIBRARY_OF_NAMES)
                        && !text(in, offsets, offset(in, offsets, self) + 1).contains(LIBRARY_AROUND);
                case 8 -> looking |= isNamed(text(in, offsets, at + 1)) && !isEasyGoing(text(in, offsets, offset(in, offsets, self) + 1));
                case 9, 10, 11 -> {
                    int owner = offset(in, offsets, at + 1);
                    String name = text(in, offsets, owner + 1);
                    boolean official = name.startsWith(INTERNALS);
                    if (official || isChild && owner == offset(in, offsets, self)) {
                        int type = offset(in, offsets, at + 3);
                        (official ? calls : inherited).add(text(in, offsets, type + 1) + text(in, offsets, type + 3));
                    } else if (name.startsWith(CRAFT_ENTITY)) {
                        int type = offset(in, offsets, at + 3);
                        String descriptor = text(in, offsets, type + 3);
                        if (text(in, offsets, type + 1).equals(Grafts.GET_HANDLE) && descriptor.startsWith("()L" + INTERNALS)) {
                            handles.computeIfAbsent(name.replace('/', '.'), ignored -> new HashSet<>()).add(descriptor);
                        } else if (descriptor.startsWith(VIEW) && text(in, offsets, type + 1).equals(ConstantDescs.INIT_NAME)) {
                            views.computeIfAbsent((Relinker.isView(name) ? Relinker.wholeView(name) : name).replace('/', '.'), ignored -> new HashSet<>()).add(descriptor);
                        }
                    } else if (!name.startsWith(JAVA) && !name.startsWith(API)) {
                        int type = offset(in, offsets, at + 3);
                        uses.computeIfAbsent(name, ignored -> new HashSet<>()).add(text(in, offsets, type + 1) + text(in, offsets, type + 3));
                    }
                }
                default -> { }
            }
        }
        if (isChild && !parent.startsWith(JAVA)) {
            Set<String> declared = declared(in, offsets);
            children.put(text(in, offsets, offset(in, offsets, self) + 1), new Child(parent, declared));
            inherited.removeAll(declared);
            if (linked) {
                calls.addAll(inherited);
            }
        }
    }

    private static boolean isNamed(String text) {
        String plain = text.replace("{}", ".");
        return text.equals(NAMED) || text.startsWith(NAMED + '.')
                || plain.equals("org.bukkit.craftbukkit.inventory.CraftItemStack")
                || CURIOUS_LIBRARIES.stream().anyMatch(group -> plain.equals(group) || plain.contains(group + ':'));
    }

    private static boolean isEasyGoing(String className) {
        return EASY_GOING.stream().anyMatch(className::contains);
    }

    /** The members of the class itself, so that what is left comes from above. */
    private static Set<String> declared(ByteBuffer in, int[] offsets) {
        int at = offsets[offsets.length - 1] + 6;
        at += 2 + 2 * Short.toUnsignedInt(in.getShort(at));
        Set<String> names = new HashSet<>();
        for (int kind = 0; kind < 2; kind++) {
            int left = Short.toUnsignedInt(in.getShort(at));
            at += 2;
            for (; left > 0; left--) {
                names.add(text(in, offsets, at + 2) + text(in, offsets, at + 4));
                int attributes = Short.toUnsignedInt(in.getShort(at + 6));
                at += 8;
                for (; attributes > 0; attributes--) {
                    at += 6 + in.getInt(at + 2);
                }
            }
        }
        return names;
    }

    private static int offset(ByteBuffer in, int[] offsets, int reference) {
        return offsets[Short.toUnsignedInt(in.getShort(reference))];
    }

    private static String text(ByteBuffer in, int[] offsets, int reference) {
        return ConstantOffsets.text(in, offset(in, offsets, reference));
    }
}
