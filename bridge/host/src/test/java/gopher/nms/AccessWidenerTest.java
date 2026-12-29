package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.IOException;
import java.io.InputStream;
import java.lang.classfile.AccessFlags;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.reflect.AccessFlag;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;
import org.junit.jupiter.api.Test;

class AccessWidenerTest {
    @SuppressWarnings("unused")
    private static class Closed {
        private static final double RATIO = 1.5;
        private final long number = 1L << 40;
        private String unseen;
        protected String name;
        public int open;

        private Closed() {}

        protected void inherited() {}

        private void wanted(int count) {}

        private void hidden() {}

        private static void shared() {}
    }

    private record Point(int x) {}

    private static ClassModel widened(Class<?> type) throws IOException {
        String file = type.getName().substring(type.getPackageName().length() + 1) + ".class";
        try (InputStream in = type.getResourceAsStream(file)) {
            return ClassFile.of().parse(new AccessWidener(Set.of("wanted(I)V", "numberJ")).widen(in.readAllBytes()));
        }
    }

    private static String flags(AccessFlags flags) {
        return flags.flags().stream().filter(flag -> flag != AccessFlag.SYNTHETIC).map(AccessFlag::name).sorted()
                .collect(Collectors.joining(" "));
    }

    @Test
    void opensWhatNobodyOverrides() throws IOException {
        ClassModel type = widened(Closed.class);
        assertEquals(true, type.flags().has(AccessFlag.PUBLIC));
        Map<String, String> fields = type.fields().stream()
                .collect(Collectors.toMap(field -> field.fieldName().stringValue(), field -> flags(field.flags())));
        assertEquals(Map.of("RATIO", "FINAL PUBLIC STATIC", "number", "PUBLIC", "unseen", "PRIVATE", "name", "PUBLIC", "open", "PUBLIC"), fields);
        Map<String, String> methods = type.methods().stream()
                .collect(Collectors.toMap(method -> method.methodName().stringValue(), method -> flags(method.flags())));
        assertEquals(Map.of("<init>", "PUBLIC", "inherited", "PUBLIC", "wanted", "PUBLIC", "hidden", "PRIVATE",
                "shared", "PUBLIC STATIC"), methods);
    }

    @Test
    void leavesTheFieldsOfRecordsFinal() throws IOException {
        assertEquals("FINAL PRIVATE", flags(widened(Point.class).fields().getFirst().flags()));
    }
}
