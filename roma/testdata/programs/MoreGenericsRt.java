import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.lang.reflect.AnnotatedParameterizedType;
import java.lang.reflect.AnnotatedType;
import java.lang.reflect.Method;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.lang.reflect.TypeVariable;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** Generic types at run time: type tokens, captures, arrays, type variables and annotations. */
public class MoreGenericsRt {
    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    @Retention(RetentionPolicy.RUNTIME)
    @Target({ ElementType.TYPE, ElementType.FIELD, ElementType.METHOD, ElementType.PARAMETER,
        ElementType.TYPE_USE })
    @interface MoreGenericsRtMarked {
        String value() default "none";
    }

    static abstract class MoreGenericsRtToken<T> {
        private final Type type;

        MoreGenericsRtToken() {
            Type superType = getClass().getGenericSuperclass();
            type = ((ParameterizedType) superType).getActualTypeArguments()[0];
        }

        Type type() {
            return type;
        }
    }

    static class MoreGenericsRtStringToken extends MoreGenericsRtToken<String> {
    }

    static class MoreGenericsRtListToken extends MoreGenericsRtToken<List<String>> {
    }

    static class MoreGenericsRtMapToken extends MoreGenericsRtToken<Map<String, List<Integer>>> {
    }

    static class MoreGenericsRtRawToken extends MoreGenericsRtToken {
    }

    static class MoreGenericsRtPair<A, B extends Comparable<B>> {
        A first;
        B second;
    }


    static <T> T identity(T value) {
        return value;
    }

    static <T extends Comparable<? super T>> T largest(T one, T two) {
        return one.compareTo(two) >= 0 ? one : two;
    }

    @MoreGenericsRtMarked("method")
    static List<@MoreGenericsRtMarked("element") String> annotated(@MoreGenericsRtMarked("param") String name)
            throws MoreGenericsRtChecked {
        return new ArrayList<>();
    }

    static class MoreGenericsRtChecked extends Exception {
    }

    @MoreGenericsRtMarked("class")
    static class MoreGenericsRtAnnotated {
        @MoreGenericsRtMarked("field")
        List<@MoreGenericsRtMarked("element") String> values;

        List<@MoreGenericsRtMarked("element") String> plain;

        String bare;
    }

    static void tokens() {
        Type string = new MoreGenericsRtStringToken().type();
        s("token.string", String.valueOf(string));
        p("token.stringParameterized", string instanceof ParameterizedType);
        Type list = new MoreGenericsRtListToken().type();
        s("token.list", String.valueOf(list));
        p("token.listParameterized", list instanceof ParameterizedType);
        ParameterizedType parameterized = (ParameterizedType) list;
        s("token.listRaw", String.valueOf(parameterized.getRawType()));
        i("token.listArguments", parameterized.getActualTypeArguments().length);
        s("token.listArgument", String.valueOf(parameterized.getActualTypeArguments()[0]));
        s("token.listOwner", String.valueOf(parameterized.getOwnerType()));
        s("token.listEquals", String.valueOf(list.equals(new MoreGenericsRtListToken().type())));
        p("token.listHashEquals", list.hashCode() == new MoreGenericsRtListToken().type().hashCode());
        s("token.map", String.valueOf(new MoreGenericsRtMapToken().type()));
        ParameterizedType map = (ParameterizedType) new MoreGenericsRtMapToken().type();
        s("token.mapArgument", String.valueOf(map.getActualTypeArguments()[0]));
        s("token.mapInner", String.valueOf(map.getActualTypeArguments()[1]));
        p("token.mapInnerParameterized", map.getActualTypeArguments()[1] instanceof ParameterizedType);
        try {
            MoreGenericsRtRawToken raw = new MoreGenericsRtRawToken();
            s("token.raw", String.valueOf(raw.type()));
        } catch (Throwable e) {
            err("token.raw", e);
        }
        p("token.rawIsClass", Object.class instanceof Class);
        s("token.className", String.valueOf(MoreGenericsRtListToken.class.getTypeName()));
        s("token.canonical", String.valueOf(MoreGenericsRtPair.class.getTypeParameters()[0]));
    }

    static void typeVariables() {
        TypeVariable<?>[] parameters = MoreGenericsRtPair.class.getTypeParameters();
        i("var.count", parameters.length);
        s("var.first", String.valueOf(parameters[0]));
        s("var.second", String.valueOf(parameters[1]));
        i("var.firstBounds", parameters[0].getBounds().length);
        i("var.secondBounds", parameters[1].getBounds().length);
        s("var.secondBound", String.valueOf(parameters[1].getBounds()[0]));
        s("var.declaration", String.valueOf(parameters[0].getGenericDeclaration()));
        p("var.declarationIsClass", parameters[0].getGenericDeclaration() == MoreGenericsRtPair.class);
        try {
            java.lang.reflect.Field field = MoreGenericsRtPair.class.getDeclaredField("second");
            s("var.fieldType", String.valueOf(field.getGenericType()));
            p("var.fieldIsVariable", field.getGenericType() instanceof TypeVariable);
            TypeVariable<?> bound = (TypeVariable<?>) field.getGenericType();
            s("var.fieldBound", String.valueOf(bound.getBounds()[0]));
        } catch (Throwable e) {
            err("var.fieldType", e);
        }
        try {
            Method method = MoreGenericsRt.class.getMethod("identity", Object.class);
            s("var.methodReturn", String.valueOf(method.getGenericReturnType()));
            s("var.methodParam", String.valueOf(method.getGenericParameterTypes()[0]));
            TypeVariable<?> variable = (TypeVariable<?>) method.getGenericReturnType();
            s("var.methodOwner", String.valueOf(variable.getGenericDeclaration()));
            i("var.methodName", variable.getName().length());
            s("var.methodBounds", String.valueOf(variable.getBounds()[0]));
        } catch (Throwable e) {
            err("var.methodReturn", e);
        }
    }

    static int sumWildcards(List<? extends Number> values) {
        double total = 0;
        for (Number value : values) {
            total += value.doubleValue();
        }
        return (int) total;
    }

    static double sumBounded(List<? extends Number> values) {
        double total = 0;
        for (Number value : values) {
            total += value.doubleValue();
        }
        return total;
    }

    static <T> Class<?> classOf(List<T> values) {
        return values.isEmpty() ? null : values.get(0).getClass();
    }

    static Class<?> classOfWildcard(List<?> values) {
        return values.isEmpty() ? null : values.get(0).getClass();
    }

    static <T> boolean sameType(T one, T two) {
        return one == null ? two == null : one.equals(two);
    }

    static void captures() {
        List<Number> numbers = Arrays.asList(1, 2.5, 3L);
        i("cap.sumWildcards", sumWildcards(numbers));
        s("cap.sumBounded", String.format(Locale.ROOT, "%.2f", sumBounded(numbers)));
        s("cap.sumEmpty", String.format(Locale.ROOT, "%.2f", sumBounded(new ArrayList<Integer>())));
        s("cap.classOf", String.valueOf(classOf(numbers)));
        s("cap.classOfEmpty", String.valueOf(classOf(new ArrayList<Integer>())));
        s("cap.classOfWildcard", String.valueOf(classOfWildcard(numbers)));
        s("cap.classOfNull", String.valueOf(classOfWildcard(new ArrayList<>())));
        p("cap.sameType", sameType("a", "a"));
        p("cap.sameTypeDiffers", sameType("a", "b"));
        p("cap.sameTypeNull", sameType(null, null));
        p("cap.sameTypeNullOne", sameType(null, "b"));
        s("cap.largest", String.valueOf(largest("beta", "alpha")));
        s("cap.largestNumbers", String.valueOf(largest(3, 9)));
        List<String> inferred = Collections.emptyList();
        i("cap.inferredSize", inferred.size());
        p("cap.inferredEmpty", inferred.isEmpty());
        s("cap.inferredClass", inferred.getClass().getName());
        s("cap.inferredEquals", String.valueOf(inferred.equals(new ArrayList<String>())));
        try {
            Method largest = MoreGenericsRt.class.getMethod("largest", Comparable.class, Comparable.class);
            s("cap.methodParams", String.valueOf(largest.getGenericParameterTypes()[0]));
            s("cap.methodReturn", String.valueOf(largest.getGenericReturnType()));
            s("cap.methodName", largest.getName());
        } catch (Throwable e) {
            err("cap.methodParams", e);
        }
        Map<String, List<Integer>> nested = new HashMap<>();
        nested.put("key", new ArrayList<>());
        s("cap.nestedType", String.valueOf(nested.getClass().getName()));
        i("cap.nestedSize", nested.get("key").size());
        p("cap.nestedEmpty", nested.get("key").isEmpty());
    }

    static void genericArrays() {
        List<String>[] lists = new List[4];
        s("arr.component", String.valueOf(lists.getClass().getComponentType()));
        s("arr.name", lists.getClass().getName());
        s("arr.typeName", lists.getClass().getTypeName());
        p("arr.isArray", lists.getClass().isArray());
        p("arr.componentIsRaw", lists.getClass().getComponentType() == List.class);
        lists[0] = new ArrayList<>();
        lists[0].add("x");
        s("arr.stored", String.valueOf(lists[0]));
        Object[] wider = lists;
        try {
            wider[0] = new ArrayList<Integer>();
            s("arr.widened", String.valueOf(wider[0]));
        } catch (Throwable e) {
            err("arr.widened", e);
        }
        List<Integer>[] typed = (List<Integer>[]) (Object) lists;
        p("arr.typedSame", (Object) typed == (Object) lists);
        ArrayList<String>[] concrete = (ArrayList<String>[]) new ArrayList[2];
        s("arr.concreteComponent", String.valueOf(concrete.getClass().getComponentType()));
        s("arr.concreteName", concrete.getClass().getName());
        Map<String, Integer>[] maps = new HashMap[1];
        maps[0] = new HashMap<>();
        s("arr.map", String.valueOf(maps[0]));
        s("arr.mapComponent", String.valueOf(maps.getClass().getComponentType()));
        int[][] matrix = new int[2][];
        s("arr.matrixComponent", String.valueOf(matrix.getClass().getComponentType()));
        s("arr.matrixInner", String.valueOf(matrix.getClass().getComponentType().getComponentType()));
        String[] names = new String[1];
        s("arr.stringComponent", String.valueOf(names.getClass().getComponentType()));
        List<? extends Number>[] wildcards = new List[1];
        s("arr.wildcardComponent", String.valueOf(wildcards.getClass().getComponentType()));
        try {
            List[] polluted = new List[1];
            polluted[0] = new ArrayList<Integer>();
            polluted[0].add(7);
            @SuppressWarnings("unchecked")
            List<String> view = (List<String>) polluted[0];
            String text = view.get(0);
            s("arr.pollutedGet", text);
        } catch (Throwable e) {
            err("arr.pollutedGet", e);
        }
        try {
            List<String>[] wrong = (List<String>[]) (Object) new Integer[2];
            s("arr.wrongCast", String.valueOf(wrong.length));
        } catch (Throwable e) {
            err("arr.wrongCast", e);
        }
        s("arr.emptyComponent", String.valueOf(new List[0].getClass().getComponentType()));
    }

    static class MoreGenericsRtOuter<X> {
        class Inner<Y> {
            X held;
        }
    }

    static MoreGenericsRtOuter<String>.Inner<Integer> held;

    static void bounds() {
        try {
            java.lang.reflect.Field field = MoreGenericsRt.class.getDeclaredField("held");
            ParameterizedType type = (ParameterizedType) field.getGenericType();
            s("bound.owner", String.valueOf(type.getOwnerType()));
            p("bound.ownerParameterized", type.getOwnerType() instanceof ParameterizedType);
            s("bound.ownerArgument", String.valueOf(
                ((ParameterizedType) type.getOwnerType()).getActualTypeArguments()[0]));
            s("bound.argument", String.valueOf(type.getActualTypeArguments()[0]));
            s("bound.raw", String.valueOf(type.getRawType()));
            p("bound.rawIsClass", type.getRawType() instanceof Class);
        } catch (Throwable e) {
            err("bound.owner", e);
        }
        TypeVariable<?>[] parameters = MoreGenericsRtPair.class.getTypeParameters();
        s("bound.boundName", parameters[1].getBounds()[0].getTypeName());
        s("bound.boundClass", parameters[1].getBounds()[0].getClass().getName());
        p("bound.boundIsClass", parameters[1].getBounds()[0] instanceof Class);
        s("bound.unboundedName", parameters[0].getBounds()[0].getTypeName());
        s("bound.declaration", String.valueOf(parameters[1].getGenericDeclaration()));
        s("bound.identity", String.valueOf(identity(5)));
        p("bound.identityNull", identity(null) == null);
        s("bound.largest", String.valueOf(largest("beta", "alpha")));
        List<Number> mixed = Arrays.asList(1, 2L, 3.5);
        s("bound.mixed", String.valueOf(sumBounded(mixed)));
        i("bound.mixedTruncated", sumWildcards(mixed));
        p("bound.listIsCollection", new ArrayList<String>() instanceof java.util.Collection);
        s("bound.toString", String.valueOf(MoreGenericsRtListToken.class.getTypeParameters().length));
    }

    static void annotations() {
        p("ann.classPresent", MoreGenericsRtAnnotated.class.isAnnotationPresent(MoreGenericsRtMarked.class));
        MoreGenericsRtMarked onClass = MoreGenericsRtAnnotated.class.getAnnotation(MoreGenericsRtMarked.class);
        s("ann.classValue", onClass == null ? "none" : onClass.value());
        i("ann.declaredCount", MoreGenericsRtAnnotated.class.getDeclaredAnnotations().length);
        try {
            java.lang.reflect.Field field = MoreGenericsRtAnnotated.class.getDeclaredField("values");
            AnnotatedType fieldType = field.getAnnotatedType();
            i("ann.fieldAnnotations", fieldType.getAnnotations().length);
            p("ann.fieldParameterized", fieldType instanceof AnnotatedParameterizedType);
            AnnotatedType[] arguments = ((AnnotatedParameterizedType) fieldType)
                .getAnnotatedActualTypeArguments();
            i("ann.fieldArguments", arguments.length);
            i("ann.fieldArgumentAnnotations", arguments[0].getAnnotations().length);
            s("ann.fieldArgumentValue", ((MoreGenericsRtMarked) arguments[0].getAnnotations()[0]).value());
            s("ann.fieldArgumentType", String.valueOf(arguments[0].getType().getTypeName()));
            s("ann.fieldType", String.valueOf(fieldType.getType().getTypeName()));
            s("ann.fieldDeclared", field.getDeclaredAnnotation(MoreGenericsRtMarked.class).value());
            i("ann.fieldDeclaredCount", field.getDeclaredAnnotations().length);
            AnnotatedType plain = MoreGenericsRtAnnotated.class.getDeclaredField("plain").getAnnotatedType();
            i("ann.plainArgumentAnnotations",
                ((AnnotatedParameterizedType) plain).getAnnotatedActualTypeArguments()[0].getAnnotations().length);
            AnnotatedType bare = MoreGenericsRtAnnotated.class.getDeclaredField("bare").getAnnotatedType();
            p("ann.bareParameterized", bare instanceof AnnotatedParameterizedType);
            i("ann.bareAnnotations", bare.getAnnotations().length);
            i("ann.fieldGenerics", field.getGenericType() instanceof ParameterizedType ? 1 : 0);
        } catch (Throwable e) {
            err("ann.fieldTypeAnnotations", e);
        }
        try {
            Method method = MoreGenericsRt.class.getMethod("annotated", String.class);
            p("ann.methodPresent", method.isAnnotationPresent(MoreGenericsRtMarked.class));
            s("ann.methodValue", method.getAnnotation(MoreGenericsRtMarked.class).value());
            i("ann.methodReturnAnnotations", method.getAnnotatedReturnType().getAnnotations().length);
            i("ann.methodParamAnnotations",
                method.getAnnotatedParameterTypes()[0].getAnnotations().length);
            i("ann.methodThrows", method.getExceptionTypes().length);
            AnnotatedType returnType = method.getAnnotatedReturnType();
            p("ann.returnTypeParameterized", returnType instanceof AnnotatedParameterizedType);
            AnnotatedType[] arguments = ((AnnotatedParameterizedType) returnType)
                .getAnnotatedActualTypeArguments();
            i("ann.returnTypeArguments", arguments.length);
            i("ann.returnTypeArgAnnotations", arguments[0].getAnnotations().length);
            s("ann.returnTypeArgType", String.valueOf(arguments[0].getType().getTypeName()));
            s("ann.returnTypeArgValue", ((MoreGenericsRtMarked) arguments[0].getAnnotations()[0]).value());
            i("ann.methodGenericReturn", method.getGenericReturnType() instanceof ParameterizedType ? 1 : 0);
        } catch (Throwable e) {
            err("ann.methodValue", e);
        }
    }

    public static void main(String[] args) {
        tokens();
        typeVariables();
        captures();
        genericArrays();
        bounds();
        annotations();
    }
}