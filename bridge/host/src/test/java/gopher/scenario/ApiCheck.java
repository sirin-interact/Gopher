package gopher.scenario;

import gopher.boot.HostContext;
import gopher.boot.HostRuntime;
import gopher.synth.ClassInfo;
import gopher.synth.Synthesizer;
import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.jar.JarFile;

/** Initialises every class of the API and implements every abstract type in it. */
final class ApiCheck {
    private static final int SPECIAL = ClassFile.ACC_ANNOTATION | ClassFile.ACC_ENUM;

    private ApiCheck() {}

    static void run(HostRuntime runtime, Path apiJar) throws IOException {
        List<String> names = new ArrayList<>();
        try (JarFile jar = new JarFile(apiJar.toFile())) {
            Collections.list(jar.entries()).stream().map(entry -> entry.getName())
                    .filter(name -> name.endsWith(".class"))
                    .forEach(name -> names.add(name.substring(0, name.length() - 6)));
        }
        initialise(names);
        implement(names, HostContext.current().synthesizer());
    }

    private static void initialise(List<String> names) {
        int initialised = 0;
        for (String name : names) {
            try {
                Class.forName(name.replace('/', '.'), true, ApiCheck.class.getClassLoader());
                initialised++;
            } catch (ClassNotFoundException | LinkageError e) {
                Scenario.result("uninitialised", name + " " + rootCause(e));
            }
        }
        Scenario.result("initialised", initialised + "/" + names.size());
    }

    private static void implement(List<String> names, Synthesizer synthesizer) {
        int implemented = 0;
        long start = System.nanoTime();
        for (String name : names) {
            ClassInfo info = synthesizer.index().get(name);
            boolean candidate = info.isAbstract() && !info.sealed() && (info.flags() & SPECIAL) == 0
                    && (info.flags() & ClassFile.ACC_PUBLIC) != 0
                    && (info.isInterface() || info.constructors().contains("()V"));
            if (!candidate) {
                continue;
            }
            try {
                Object instance = synthesizer.create(name.replace('/', '.'), null);
                assert instance != null;
                implemented++;
            } catch (RuntimeException | LinkageError e) {
                Scenario.result("unimplemented", name + " " + rootCause(e));
            }
        }
        Scenario.result("implemented", implemented);
        Scenario.result("implemented.ms", (System.nanoTime() - start) / 1_000_000);
    }

    private static Throwable rootCause(Throwable e) {
        Throwable cause = e;
        while (cause.getCause() != null) {
            cause = cause.getCause();
        }
        return cause;
    }
}
