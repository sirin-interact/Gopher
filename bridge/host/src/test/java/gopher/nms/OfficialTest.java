package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import org.junit.jupiter.api.Test;

class OfficialTest {
    private static final class Loader extends ClassLoader {
        Class<?> make(int value) {
            String name = "example.SameName";
            int flags = ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC;
            byte[] bytes = ClassFile.of().build(ClassDesc.of(name), type -> {
                type.withField("number", ConstantDescs.CD_int, flags);
                type.withMethodBody("value", MethodTypeDesc.of(ConstantDescs.CD_int), flags,
                        code -> code.loadConstant(value).ireturn());
            });
            return defineClass(name, bytes, 0, bytes.length);
        }
    }

    @Test
    void methodsBelongToTheirClassLoader() {
        Class<?> first = new Loader().make(1);
        Class<?> second = new Loader().make(2);
        assertEquals(1, Official.callStatic(first, "value"));
        assertEquals(2, Official.callStatic(second, "value"));
        assertEquals(1, Official.callStatic(first, "value"));
    }

    @Test
    void fieldsBelongToTheirClassLoader() {
        Class<?> first = new Loader().make(1);
        Class<?> second = new Loader().make(2);
        assertSame(first, Official.field(first, "number").getDeclaringClass());
        assertSame(second, Official.field(second, "number").getDeclaringClass());
        assertSame(Official.field(first, "number"), Official.field(first, "number"));
    }

    private static final class Overloads {
        private final int value;

        private Overloads(int value) {
            this.value = value;
        }

        private Overloads(String text) {
            this(text == null ? -1 : text.length());
        }

        private int add(int n) {
            return value + n;
        }

        private int add(String text) {
            return text == null ? value : value + text.length();
        }

        private static int add(Number n) {
            return n.intValue();
        }
    }

    @Test
    void checkTheArgumentsAgainForEachCall() {
        Object target = Official.create(Overloads.class, 4);
        assertEquals(5, Official.call(target, "add", 1));
        assertEquals(7, Official.call(target, "add", "abc"));
        assertEquals(4, Official.call(target, "add", (Object) null));
        assertEquals(1, Official.callStatic(Overloads.class, "add", 1));
        assertThrows(IllegalStateException.class, () -> Official.call(target, "add", 1L));
        assertThrows(IllegalStateException.class, () -> Official.call(target, "add"));
        assertEquals(6, Official.call(target, "add", 2));

        Object other = Official.create(Overloads.class, (Object) null);
        assertEquals(2, Official.call(other, "add", 3));
        assertThrows(IllegalStateException.class, () -> Official.create(Overloads.class, 1L));
    }
}
