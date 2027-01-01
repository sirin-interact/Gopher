// Annots: run-time annotations with every kind of member, inherited, repeated
// and on parameters.
import java.util.Comparator;
import java.lang.annotation.Annotation;
import java.lang.reflect.AnnotatedElement;
import java.lang.reflect.Method;
import java.lang.annotation.ElementType;
import java.lang.annotation.Inherited;
import java.lang.annotation.Repeatable;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.lang.reflect.Parameter;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.Map;

enum AnnotsScope { MILD, STRONG, WILD }

@Retention(RetentionPolicy.RUNTIME)
@interface AnnotsInner {
    String value();
}

@AnnotsMarker(where = "annotation-type")
@Retention(RetentionPolicy.RUNTIME)
@Target({ ElementType.TYPE, ElementType.METHOD, ElementType.FIELD,
        ElementType.CONSTRUCTOR, ElementType.PARAMETER,
        ElementType.TYPE_PARAMETER, ElementType.TYPE_USE })
@Inherited
@interface AnnotsMeta {
    String value();

    int count() default 3;

    String[] tags() default {};

    String[] words() default { "one", "two" };

    AnnotsScope scope() default AnnotsScope.MILD;

    Class<?> type() default Object.class;

    AnnotsInner nested() default @AnnotsInner("(inner)");
}

@Retention(RetentionPolicy.RUNTIME)
@Target(ElementType.ANNOTATION_TYPE)
@interface AnnotsMarker {
    String where();
}

@Retention(RetentionPolicy.RUNTIME)
@Target({ ElementType.TYPE, ElementType.METHOD })
@Repeatable(AnnotsTags.class)
@interface AnnotsTag {
    String name();

    int order() default 0;
}

@Retention(RetentionPolicy.RUNTIME)
@Target({ ElementType.TYPE, ElementType.METHOD })
@interface AnnotsTags {
    AnnotsTag[] value();
}

@Retention(RetentionPolicy.RUNTIME)
@Target(ElementType.TYPE)
@interface AnnotsLevelled {
    Class<?> value();

    String name();
}

// SOURCE retention keeps the annotation out of the class file.
@Retention(RetentionPolicy.SOURCE)
@Target(ElementType.TYPE)
@interface AnnotsSource {
    String value();
}

// CLASS retention is in the class file but not visible reflectively.
@Retention(RetentionPolicy.CLASS)
@Target(ElementType.TYPE)
@interface AnnotsByte {
    int value();
}

@AnnotsMeta("base")
@AnnotsTag(name = "type-a")
@AnnotsTag(name = "type-b", order = 2)
@AnnotsLevelled(value = AnnotsScope.class, name = "levelled")
@AnnotsSource("kept")
@AnnotsByte(9)
class AnnotsBase {
    @AnnotsMeta(value = "field", count = 5)
    String field;

    AnnotsBase() {
    }

    AnnotsBase(int unused) {
    }

    @AnnotsMeta(value = "method", count = 7, tags = { "a", "b" }, scope = AnnotsScope.STRONG,
            type = AnnotsScope.class, nested = @AnnotsInner("inner"), words = { "x" })
    @AnnotsTag(name = "method-tag")
    String work(@AnnotsMeta(value = "param") AnnotsScope scope, int number) {
        return scope + "/" + number;
    }

    @AnnotsMeta("no-members")
    String plain() {
        return "plain";
    }

    @AnnotsMeta("unrelated")
    <@AnnotsMeta("type-parameter") T> T pick(T first, T second) {
        return first;
    }

    @AnnotsMeta("bare")
    void bare() {
    }
}

class AnnotsChild extends AnnotsBase {
    @Override
    String work(@AnnotsMeta(value = "override") AnnotsScope scope, int number) {
        return super.work(scope, number);
    }

    @AnnotsTag(name = "child-only")
    void extra() {
    }
}

@AnnotsMeta("interface")
interface AnnotsPing {
    @AnnotsMeta("interface-method")
    void ping();
}

class AnnotsPong implements AnnotsPing {
    @Override
    public void ping() {
    }
}

public class Annots {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static String describe(Annotation a) {
        if (a == null) {
            return "null";
        }
        StringBuilder sb = new StringBuilder();
        sb.append(a.annotationType().getSimpleName()).append("(");
        List<String> names = new ArrayList<>();
        for (Method m : a.annotationType().getDeclaredMethods()) {
            names.add(m.getName());
        }
        java.util.Collections.sort(names);
        sb.append(String.join(", ", names)).append(")");
        return sb.toString();
    }

    @SuppressWarnings("unchecked")
    static Map<String, Object> readValues(Annotation a) {
        try {
            Method reader = a.getClass().getMethod("annotationValues");
            return (Map<String, Object>) reader.invoke(a);
        } catch (ReflectiveOperationException e) {
            err("values.read", e);
            return new java.util.HashMap<>();
        }
    }

    static List<String> names(Annotation[] all) {
        List<String> out = new ArrayList<>();
        for (Annotation a : all) {
            out.add(a.annotationType().getSimpleName());
        }
        return out;
    }

    public static void main(String[] args) {
        membersOnTypes();
        inherited();
        repeated();
        parameters();
        metaAndRetention();
        equalityAndValues();
        failurePaths();
    }

    static void membersOnTypes() {
        Class<AnnotsBase> base = AnnotsBase.class;
        s("base.annotations", names(base.getAnnotations()));
        s("base.present.meta", base.isAnnotationPresent(AnnotsMeta.class));
        s("base.present.byte", base.isAnnotationPresent(AnnotsByte.class));
        AnnotsMeta meta = base.getAnnotation(AnnotsMeta.class);
        s("base.meta.value", meta.value());
        s("base.meta.count", meta.count());
        s("base.meta.tags", Arrays.toString(meta.tags()));
        s("base.meta.words", Arrays.toString(meta.words()));
        s("base.meta.scope", meta.scope());
        s("base.meta.type", meta.type().getName());
        s("base.meta.nested", meta.nested().value());
        s("base.meta.nested.type", meta.nested().annotationType().getSimpleName());
        // The text of an annotation proxy has no fixed member order, so only
        // the members themselves are printed.
        s("base.meta.class", meta.toString().startsWith("@AnnotsMeta("));
        s("base.meta.typeName", meta.annotationType().getName());
        s("base.meta.annotation", meta.annotationType().isAnnotation());
        s("base.meta.equals", meta.equals(base.getAnnotation(AnnotsMeta.class)));
        s("base.meta.hashCode", meta.hashCode() == base.getAnnotation(AnnotsMeta.class).hashCode());
        AnnotsLevelled levelled = base.getAnnotation(AnnotsLevelled.class);
        s("base.levelled.name", levelled.name());
        s("base.levelled.value", levelled.value().getSimpleName());
        s("base.meta.declared", names(base.getDeclaredAnnotations()));
        Method work = null;
        try {
            work = AnnotsBase.class.getDeclaredMethod("work", AnnotsScope.class, int.class);
        } catch (NoSuchMethodException e) {
            err("work.lookup", e);
        }
        if (work != null) {
            AnnotsMeta full = work.getAnnotation(AnnotsMeta.class);
            s("work.meta.value", full.value());
            s("work.meta.count", full.count());
            s("work.meta.tags", Arrays.toString(full.tags()));
            s("work.meta.words", Arrays.toString(full.words()));
            s("work.meta.scope", full.scope());
            s("work.meta.type", full.type().getSimpleName());
            s("work.meta.nested", full.nested().value());
            s("work.meta.nested.type", full.nested().annotationType().getSimpleName());
            s("work.annotations", names(work.getAnnotations()));
            try {
                s("work.invoke", work.invoke(new AnnotsBase(), AnnotsScope.WILD, 4));
            } catch (ReflectiveOperationException e) {
                err("work.invoke", e);
            }
            s("work.name", work.getName());
            s("work.return", work.getReturnType().getSimpleName());
        }
        AnnotsMeta bare = null;
        try {
            bare = AnnotsBase.class.getDeclaredMethod("bare").getAnnotation(AnnotsMeta.class);
        } catch (NoSuchMethodException e) {
            err("bare.lookup", e);
        }
        if (bare != null) {
            s("bare.meta", bare.value() + "/" + bare.count() + "/" + bare.scope());
        }
        s("field.meta", AnnotsBase.class.getDeclaredFields()[0]
                .getAnnotation(AnnotsMeta.class).value());
    }

    static void inherited() {
        s("child.annotations", names(AnnotsChild.class.getAnnotations()));
        s("child.present.meta", AnnotsChild.class.isAnnotationPresent(AnnotsMeta.class));
        AnnotsMeta childMeta = AnnotsChild.class.getAnnotation(AnnotsMeta.class);
        s("child.meta.value", childMeta == null ? "null" : childMeta.value());
        s("child.declared.meta", names(AnnotsChild.class.getDeclaredAnnotations()));
        s("child.present.tags", AnnotsChild.class.isAnnotationPresent(AnnotsTag.class));
        // The repeated tags of the super class are visible but not declared here.
        s("child.tags.byType", AnnotsChild.class.getAnnotationsByType(AnnotsTag.class).length);
        s("child.tags.declaredOnly",
                AnnotsChild.class.getDeclaredAnnotationsByType(AnnotsTag.class).length);
        Method childWork = null;
        Method baseWork = null;
        try {
            childWork = AnnotsChild.class.getMethod("work", AnnotsScope.class, int.class);
            baseWork = AnnotsBase.class.getDeclaredMethod("work", AnnotsScope.class, int.class);
        } catch (NoSuchMethodException e) {
            err("work.inherited.lookup", e);
        }
        if (childWork != null && baseWork != null) {
            s("child.work.meta", childWork.getAnnotation(AnnotsMeta.class).value());
            s("child.work.declared", names(childWork.getDeclaredAnnotations()));
            s("base.work.meta", baseWork.getAnnotation(AnnotsMeta.class).value());
            // Method annotations are not inherited by overriding methods.
            s("child.work.inherited.meta", childWork.getAnnotation(AnnotsMeta.class) != null
                    && childWork.getAnnotation(AnnotsMeta.class).value().equals("method"));
        }
        s("pong.annotations", names(AnnotsPong.class.getAnnotations()));
        s("pong.present.meta", AnnotsPong.class.isAnnotationPresent(AnnotsMeta.class));
        try {
            s("pong.method.meta", AnnotsPong.class.getMethod("ping")
                    .getAnnotation(AnnotsMeta.class) == null);
            s("ping.interface.meta", AnnotsPing.class.getAnnotation(AnnotsMeta.class).value());
            s("ping.method.meta", AnnotsPing.class.getMethod("ping")
                    .getAnnotation(AnnotsMeta.class).value());
        } catch (NoSuchMethodException e) {
            err("ping.lookup", e);
        }
        // An inherited annotation keeps its own members when read through the subclass.
        s("inherited.count", AnnotsChild.class.getAnnotation(AnnotsMeta.class).count());
        s("inherited.scope", AnnotsChild.class.getAnnotation(AnnotsMeta.class).scope());
    }

    static void repeated() {
        AnnotsTag[] typeTags = AnnotsBase.class.getAnnotationsByType(AnnotsTag.class);
        s("type.repeated.count", typeTags.length);
        for (AnnotsTag t : typeTags) {
            s("type.repeated.tag", t.name() + "/" + t.order());
        }
        AnnotsTags container = AnnotsBase.class.getAnnotation(AnnotsTags.class);
        s("type.container", describe(container));
        s("type.container.count", container.value().length);
        s("type.container.names", container.value()[0].name() + ","
                + container.value()[1].name() + "," + container.value()[1].order());
        s("type.declared.repeated",
                AnnotsBase.class.getDeclaredAnnotationsByType(AnnotsTag.class).length);
        Method work = null;
        try {
            work = AnnotsBase.class.getDeclaredMethod("work", AnnotsScope.class, int.class);
        } catch (NoSuchMethodException e) {
            err("work.repeated.lookup", e);
        }
        if (work != null) {
            s("work.repeated.count", work.getAnnotationsByType(AnnotsTag.class).length);
            s("work.repeated.name", work.getAnnotationsByType(AnnotsTag.class)[0].name());
            s("work.container", describe(work.getAnnotation(AnnotsTags.class)));
        }
        Method extra = null;
        try {
            extra = AnnotsChild.class.getDeclaredMethod("extra");
        } catch (NoSuchMethodException e) {
            err("extra.lookup", e);
        }
        if (extra != null) {
            s("extra.repeated", extra.getAnnotationsByType(AnnotsTag.class).length);
            s("extra.order", extra.getAnnotationsByType(AnnotsTag.class)[0].order());
        }
        // isAnnotationPresent sees a repeated annotation without the container.
        s("type.isAnnotated.tag", AnnotsBase.class.isAnnotationPresent(AnnotsTag.class));
        s("type.isAnnotated.container", AnnotsBase.class.isAnnotationPresent(AnnotsTags.class));
        s("tag.container.type", AnnotsTag.class.getAnnotation(Repeatable.class).value().getName());
        s("tag.repeatable", AnnotsTag.class.isAnnotationPresent(Repeatable.class));
        s("meta.repeatable", AnnotsMeta.class.isAnnotationPresent(Repeatable.class));
    }

    static void parameters() {
        Method work = null;
        try {
            work = AnnotsBase.class.getDeclaredMethod("work", AnnotsScope.class, int.class);
        } catch (NoSuchMethodException e) {
            err("work.params.lookup", e);
        }
        if (work != null) {
            Parameter[] params = work.getParameters();
            s("params.count", params.length);
            s("params.types", params[0].getType().getSimpleName() + ","
                    + params[1].getType().getSimpleName());
            s("params.first.meta", describe(params[0].getAnnotation(AnnotsMeta.class)));
            s("params.first.value", params[0].getAnnotation(AnnotsMeta.class).value());
            s("params.second.meta", params[1].getAnnotation(AnnotsMeta.class) == null);
            s("params.first.present", params[0].isAnnotationPresent(AnnotsMeta.class));
            s("params.second.present", params[1].isAnnotationPresent(AnnotsMeta.class));
            s("params.first.annotations", names(params[0].getAnnotations()));
            s("params.namePresent", params[0].isNamePresent());
            s("params.first.getAnnotation", params[0].getAnnotation(AnnotsMeta.class).value());
            s("params.annotated", params[0].isAnnotationPresent(AnnotsMeta.class));
        }
        Method pick = null;
        try {
            pick = AnnotsBase.class.getDeclaredMethod("pick", Object.class, Object.class);
        } catch (NoSuchMethodException e) {
            err("pick.lookup", e);
        }
        if (pick != null) {
            try {
                java.lang.reflect.Method reader =
                        java.lang.reflect.Executable.class.getMethod("getTypeParameterAnnotations");
                s("pick.reader", reader.getDeclaringClass().getSimpleName());
                Object[][] perType = (Object[][]) reader.invoke(pick);
                s("pick.typeParam.count", perType.length);
                s("pick.typeParam.meta", perType[0].length);
                s("pick.typeParam.value", ((AnnotsMeta) perType[0][0]).value());
            } catch (ReflectiveOperationException e) {
                err("pick.typeParam", e);
            }
            s("pick.typeParams", pick.getTypeParameters().length);
        }
        try {
            java.lang.reflect.Constructor<AnnotsBase> ctor =
                    AnnotsBase.class.getConstructor(int.class);
            s("ctor.params", ctor.getParameterCount());
            s("ctor.param.meta", ctor.getParameters()[0].isAnnotationPresent(AnnotsMeta.class));
        } catch (NoSuchMethodException e) {
            err("ctor.lookup", e);
        }
        s("ctor.annotations", names(AnnotsBase.class.getDeclaredConstructors()[0]
                .getAnnotations()));
    }

    static void metaAndRetention() {
        s("marker.on.meta", AnnotsMeta.class.isAnnotationPresent(AnnotsMarker.class));
        s("marker.on.meta.where", AnnotsMeta.class.getAnnotation(AnnotsMarker.class).where());
        s("marker.retention", AnnotsMeta.class.getAnnotation(Retention.class).value().name());
        s("marker.targets", Arrays.toString(AnnotsMeta.class.getAnnotation(Target.class).value()));
        s("marker.inherited", AnnotsMeta.class.isAnnotationPresent(Inherited.class));
        s("tag.repeatable.meta",
                AnnotsTag.class.getAnnotation(Repeatable.class).value().getSimpleName());
        s("source.retention", AnnotsSource.class.getAnnotation(Retention.class).value().name());
        s("byte.retention", AnnotsByte.class.getAnnotation(Retention.class).value().name());
        // SOURCE and CLASS retention do not reach reflection.
        s("source.on.type", AnnotsBase.class.isAnnotationPresent(AnnotsSource.class));
        s("byte.on.type", AnnotsBase.class.isAnnotationPresent(AnnotsByte.class));
        s("source.byType", AnnotsBase.class.getAnnotationsByType(AnnotsSource.class).length);
        s("source.declared", AnnotsBase.class.getDeclaredAnnotations().length);
        s("scopes.values", Arrays.toString(AnnotsScope.values()));
        s("scope.valueOf", AnnotsScope.valueOf("STRONG"));
        s("scope.ordinal", AnnotsScope.WILD.ordinal());
        s("scope.name", AnnotsScope.MILD.name().toLowerCase(Locale.ROOT));
        s("scope.member.count", AnnotsMeta.class.getDeclaredMethods().length);
        for (Method m : Arrays.stream(AnnotsMeta.class.getDeclaredMethods()).sorted(Comparator.comparing(Method::getName)).toList()) {
            s("meta.member", m.getName() + ":" + m.getReturnType().getSimpleName()
                    + ":" + m.getDefaultValue());
        }
    }

    static void equalityAndValues() {
        AnnotsMeta a = AnnotsBase.class.getAnnotation(AnnotsMeta.class);
        AnnotsMeta b = AnnotsBase.class.getAnnotation(AnnotsMeta.class);
        s("equal.equals", a.equals(b));
        s("equal.reflexive", a.equals(a));
        s("equal.hashCode.equal", a.hashCode() == b.hashCode());
        s("equal.vs.field", a.equals(AnnotsBase.class.getDeclaredFields()[0]
                .getAnnotation(AnnotsMeta.class)));
        s("equal.vs.string", a.equals("base"));
        s("equal.vs.null", a.equals(null));
        Map<String, Object> values = readValues(a);
        List<String> keys = new ArrayList<>(values.keySet());
        java.util.Collections.sort(keys);
        for (String key : keys) {
            Object v = values.get(key);
            s("values." + key, v instanceof String[] ? Arrays.toString((String[]) v) : v);
        }
        s("values.count", values.size());
        s("values.member.count", a.annotationType().getDeclaredMethods().length);
        s("values.contains", values.containsKey("nested"));
        s("annotation.cast", ((Object) a).getClass().getName());
        s("annotation.proxy", ((Annotation) a).annotationType().getSimpleName());
    }

    static void failurePaths() {
        try {
            AnnotsScope.valueOf("NOPE");
            s("scope.bad", "no-error");
        } catch (IllegalArgumentException e) {
            err("scope.bad", e);
        }
        try {
            AnnotsBase.class.getDeclaredMethod("missing");
            s("method.missing", "no-error");
        } catch (NoSuchMethodException e) {
            err("method.missing", e);
        }
        try {
            s("annotated.none", AnnotsBase.class
                    .getDeclaredMethod("pick", Object.class, Object.class)
                    .getAnnotation(AnnotsLevelled.class) == null);
        } catch (NoSuchMethodException e) {
            err("annotated.none", e);
        }
        s("annotated.element", describe(AnnotsBase.class.getAnnotation(AnnotsLevelled.class)));
        AnnotatedElement[] elements = { AnnotsBase.class, AnnotsScope.class };
        for (AnnotatedElement e : elements) {
            s("annotated.each", e.getClass().getSimpleName() + ":"
                    + e.isAnnotationPresent(AnnotsMeta.class));
        }
        try {
            Method value = AnnotsMeta.class.getDeclaredMethod("value");
            Object result = value.invoke(AnnotsBase.class.getAnnotation(AnnotsMeta.class));
            s("meta.value.invoke", result);
        } catch (ReflectiveOperationException e) {
            err("meta.value.invoke", e);
        }
        try {
            Method count = AnnotsMeta.class.getDeclaredMethod("count");
            s("meta.count.default", count.getDefaultValue());
            count.invoke(AnnotsBase.class.getAnnotation(AnnotsMeta.class));
            s("meta.count.invoke", "no-error");
        } catch (ReflectiveOperationException e) {
            err("meta.count.invoke", e);
        }
        // A method that returns an annotation type is not an annotation.
        s("annotation.isAnnotation", Annotation.class.isAnnotation());
        s("scope.isAnnotation", AnnotsScope.class.isAnnotation());
        s("annotations.array", AnnotsBase.class.getAnnotations().length);
        s("annotations.empty", new Annotation[0].length);
    }
}