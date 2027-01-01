package gopher.synth;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.boot.launch.ApiLoader;
import java.lang.invoke.MethodType;
import java.lang.reflect.Field;
import java.net.URL;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class SynthesizerTest {
    private static final String ANIMAL = Shapes.Animal.class.getName();
    private static final String TRAITS = Shapes.AnimalTraits.class.getName();

    private final Synthesizer synthesizer =
            new Synthesizer(new ApiLoader(new URL[0], SynthesizerTest.class.getClassLoader()));

    @Test
    void missingMethodsGetAnHonestAnswerOrThrow() {
        List<String> reports = new ArrayList<>();
        Missing.configure(reports::add, false);
        Shapes.Animal animal = synthesizer.create(ANIMAL, null);
        assertEquals("", animal.name());
        assertEquals(0, animal.legs());
        assertEquals(0, animal.age());
        assertEquals(List.of(), animal.toys());
        assertNull(animal.owner(), "declared nullable");
        assertEquals(false, animal.isTame());
        assertEquals("nothing", animal.sound(), "defaults stay");
        animal.rename("Tom");
        assertThrows(UnsupportedOperationException.class, animal::friend, "no neutral value exists");
        assertThrows(UnsupportedOperationException.class, () -> animal.feed("fish"), "false would claim a failure");
        assertEquals(9, reports.size());
        animal.legs();
        assertEquals(9, reports.size(), "each method is reported once per caller");
        assertTrue(reports.getFirst().contains(ANIMAL + "#name()Ljava/lang/String; [host] -> neutral"), reports::toString);
    }

    @Test
    void whatShouldMakeSomethingDoesNotAnswerNothing() {
        Missing.Method method = new Missing.Method(
                new MethodRef("test.Maker", "createMap", MethodType.methodType(Object.class)), true);
        assertThrows(UnsupportedOperationException.class, method::call);
    }

    /** Looking for the caller is slow, so it stays the exception, however long the server runs. */
    @Test
    void callsAreStillSampledWhenTheirCounterOverflows() {
        String owner = "test.Overflow";
        Missing.Method method = new Missing.Method(
                new MethodRef(owner, "getAge", MethodType.methodType(int.class)), false);
        method.calls = Integer.MAX_VALUE;
        for (int i = 0; i < 1000; i++) {
            method.call();
        }
        long inspected = Missing.hits().entrySet().stream().filter(entry -> entry.getKey().startsWith(owner))
                .mapToLong(entry -> entry.getValue().sum()).sum();
        assertEquals(1, inspected);
    }

    @Test
    void strictModeAlwaysThrows() {
        Missing.configure(line -> {}, true);
        try {
            Shapes.Animal animal = synthesizer.create(ANIMAL, null);
            assertThrows(UnsupportedOperationException.class, animal::legs);
        } finally {
            Missing.configure(line -> {}, false);
        }
    }

    @Test
    void traitsImplementAndOverride() {
        Shapes.Animal animal = synthesizer.create(ANIMAL, 4, TRAITS);
        assertEquals(4, animal.legs());
        assertEquals("loud 4", animal.sound(), "a trait beats a default method");
        assertEquals("generated", animal.toString(), "a trait beats a method of Object");
    }

    @Test
    void redeclaredDefaultsHaveToBeImplemented() {
        Shapes.Louder animal = synthesizer.create(Shapes.Louder.class.getName(), null);
        assertEquals("", animal.sound());
    }

    @Test
    void handWrittenMethodsAreBridgedToOtherSignatures() {
        String name = synthesizer.register(ClassSpec.named("gopher.impl.TestDog").extending(Shapes.Dog.class.getName())
                .implementing(Shapes.Titled.class.getName()).field("tag", "java.lang.String"));
        Shapes.Titled dog = synthesizer.create(name);
        assertEquals("a dog", dog.title(), "another return type");
        assertEquals("cat", dog.friend("Tom").toString(), "a wider parameter");
        assertEquals("Rex", ((Shapes.Animal) dog).name());
    }

    @Test
    void fallbacksLeaveHandWrittenMethodsAlone() {
        String name = synthesizer.register(ClassSpec.named("gopher.impl.LegsDog").extending(Shapes.Dog.class.getName())
                .field("tag", "java.lang.String").fallbacks(Shapes.DogFallbacks.class.getName()));
        Shapes.Animal dog = synthesizer.create(name);
        assertEquals("Rex", dog.name());
        assertEquals(4, dog.legs());
    }

    @Test
    void declaredFieldsAreFoundByReflection() throws ReflectiveOperationException {
        String name = synthesizer.register(ClassSpec.named("gopher.impl.TaggedDog")
                .extending(Shapes.Dog.class.getName()).field("tag", "java.lang.String"));
        Shapes.Dog dog = synthesizer.create(name);
        Field field = dog.getClass().getDeclaredField("tag");
        field.setAccessible(true);
        field.set(dog, "replaced");
        assertEquals("replaced", dog.field$tag());
        dog.field$tag("again");
        assertEquals("again", field.get(dog));
    }

    @Test
    void genericBodyServesEveryMethod() {
        Map<String, Object> values = new HashMap<>(Map.of("legs", 3, "age", 7L, "isTame", true));
        String name = synthesizer.register(ClassSpec.named("gopher.impl.MapAnimal").implementing(ANIMAL)
                .genericBody(Shapes.MapBody.class.getName()));
        Shapes.Animal animal = synthesizer.instantiate(synthesizer.load(name), values);
        assertEquals(3, animal.legs());
        assertEquals(7L, animal.age());
        assertTrue(animal.isTame());
        assertNull(animal.name());
        animal.rename("Tom");
        assertEquals("Tom", values.get("rename"));
    }

    @Test
    void oneImplementationPerTypeAndTraits() {
        assertSame(synthesizer.implementationOf(ANIMAL), synthesizer.implementationOf(ANIMAL));
        assertEquals(false, synthesizer.implementationOf(ANIMAL) == synthesizer.implementationOf(ANIMAL, TRAITS));
    }

    @Test
    void unusableTypesAreNamed() {
        Exception sealed = assertThrows(IllegalArgumentException.class,
                () -> synthesizer.create(Shapes.Closed.class.getName(), null));
        assertTrue(sealed.getMessage().contains("is sealed"), sealed::toString);
        Exception hidden = assertThrows(IllegalArgumentException.class,
                () -> synthesizer.create(ANIMAL, null, Shapes.Hidden.class.getName()));
        assertTrue(hidden.getMessage().contains("must be public"), hidden::toString);
        assertThrows(IllegalArgumentException.class, () -> synthesizer.create("no.such.Type", null));
    }
}
