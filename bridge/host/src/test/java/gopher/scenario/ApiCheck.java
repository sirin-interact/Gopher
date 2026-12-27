package gopher.scenario;

import gopher.boot.HostContext;
import gopher.boot.HostRuntime;
import gopher.synth.ClassInfo;
import gopher.synth.Constructors;
import gopher.synth.Synthesizer;
import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.jar.JarFile;

/** Initialises every class of the API, implements every abstract type and finds a constructor for every event. */
final class ApiCheck {
    private static final int SPECIAL = ClassFile.ACC_ANNOTATION | ClassFile.ACC_ENUM;

    private ApiCheck() {}

    static void run(HostRuntime runtime, Path apiJar, Path events) throws IOException {
        List<String> names = new ArrayList<>();
        try (JarFile jar = new JarFile(apiJar.toFile())) {
            Collections.list(jar.entries()).stream().map(entry -> entry.getName())
                    .filter(name -> name.endsWith(".class"))
                    .forEach(name -> names.add(name.substring(0, name.length() - 6)));
        }
        initialise(names);
        implement(names, HostContext.current().synthesizer());
        construct(Files.readAllLines(events));
    }

    /** Lines: the descriptor of a class and the types of all arguments that the core can offer. */
    private static void construct(List<String> events) {
        int constructible = 0;
        for (String line : events) {
            String[] types = line.split(" ");
            Class<?> event = type(types[0]);
            if (event == Object.class) {
                continue;
            }
            try {
                Constructors.of(MethodType.methodType(event,
                        Arrays.stream(types).skip(1).map(ApiCheck::type).toList()));
                constructible++;
            } catch (IllegalArgumentException e) {
                Scenario.result("unconstructible", line);
            }
        }
        Scenario.result("constructible", constructible);
    }

    /** Object stands for a type that this version does not have. */
    private static Class<?> type(String name) {
        try {
            return ClassDesc.ofDescriptor(name).resolveConstantDesc(MethodHandles.lookup());
        } catch (ReflectiveOperationException e) {
            return Object.class;
        }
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
