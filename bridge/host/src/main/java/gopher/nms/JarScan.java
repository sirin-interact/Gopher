package gopher.nms;

import java.io.IOException;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.Collections;
import java.util.HashSet;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * A quick look at a plugin jar before any class of the API exists. It only finds out whether the plugin links to classes
 * of the official server, and which of their methods it calls.
 */
final class JarScan {
    private static final Pattern NAME = Pattern.compile("(?m)^name:\\s*['\"]?([^'\"#\\r\\n]*?)['\"]?\\s*(?:#.*)?$");
    private static final String INTERNALS = "net/minecraft/";
    /** Comes with the official server, too. */
    private static final String ACCOUNTS = "com/mojang/authlib/";

    final String plugin;
    /** Name and descriptor of each method that is called on an official class. */
    final Set<String> calls = new HashSet<>();
    private boolean linked;

    /** Reads only the name. */
    private JarScan(JarFile jar) throws IOException {
        plugin = name(jar);
    }

    static JarScan of(Path file, InternalsList known) throws IOException {
        try (JarFile jar = new JarFile(file.toFile(), false)) {
            JarScan scan = new JarScan(jar);
            if (known.mayNeedInternals(scan.plugin)) {
                scan.readClasses(jar);
            }
            return scan;
        }
    }

    /** Whether any class names an official one, be it only in the type of a method. */
    boolean isLinked() {
        return linked;
    }

    private static String name(JarFile jar) throws IOException {
        for (String descriptor : new String[] {"paper-plugin.yml", "plugin.yml"}) {
            JarEntry entry = jar.getJarEntry(descriptor);
            if (entry != null) {
                try (InputStream in = jar.getInputStream(entry)) {
                    Matcher name = NAME.matcher(new String(in.readAllBytes(), StandardCharsets.UTF_8));
                    if (name.find()) {
                        return name.group(1).replace(' ', '_');
                    }
                }
            }
        }
        return "";
    }

    private void readClasses(JarFile jar) throws IOException {
        for (JarEntry entry : Collections.list(jar.entries())) {
            if (entry.getName().endsWith(".class")) {
                try (InputStream in = jar.getInputStream(entry)) {
                    read(ByteBuffer.wrap(in.readAllBytes()));
                } catch (IndexOutOfBoundsException e) {
                    continue; // obfuscators leave files that are no classes
                }
            }
        }
    }

    private void read(ByteBuffer in) {
        int[] offsets = ConstantOffsets.of(in);
        for (int i = 1; i < offsets.length; i++) {
            int at = offsets[i];
            if (at == 0) {
                continue;
            }
            switch (in.get(at)) {
                case 1 -> {
                    String text = ConstantOffsets.text(in, at);
                    linked |= text.contains(INTERNALS) || text.contains(ACCOUNTS);
                }
                case 10, 11 -> {
                    int owner = offsets[Short.toUnsignedInt(in.getShort(at + 1))];
                    if (text(in, offsets, owner + 1).startsWith(INTERNALS)) {
                        int type = offsets[Short.toUnsignedInt(in.getShort(at + 3))];
                        calls.add(text(in, offsets, type + 1) + text(in, offsets, type + 3));
                    }
                }
                default -> { }
            }
        }
    }

    private static String text(ByteBuffer in, int[] offsets, int reference) {
        return ConstantOffsets.text(in, offsets[Short.toUnsignedInt(in.getShort(reference))]);
    }
}
