import java.util.Arrays;
import java.util.Locale;

/** Member, local and anonymous classes, captured values and the outer this. */
public class Inner {
    interface InnerTag {
        String tag();
    }

    static class InnerBox {
        final String name;

        InnerBox(String name) {
            this.name = name;
        }

        String open() {
            return "[" + name + "]";
        }
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        memberInner();
        shadowing();
        localClasses();
        localInBlock();
        anonymous();
        captured();
        outerThis();
        nestedLevels();
        anonymousInLoop();
        nestedShapes();
    }

    class InnerHolder {
        private final int seed;

        InnerHolder(int seed) {
            this.seed = seed;
        }

        class InnerMember {
            int value;

            String tag() {
                return "inner " + value + " outer " + InnerHolder.this.seed;
            }

            int outerValue() {
                return seed * 2;
            }
        }

        static class StaticNested {
            static int make() {
                return 42;
            }
        }

        String describe() {
            InnerMember inner = new InnerMember();
            inner.value = 3;
            return inner.tag() + " " + StaticNested.make();
        }
    }

    static void memberInner() {
        InnerHolder holder = new Inner().new InnerHolder(5);
        s("inner.describe", holder.describe());
        InnerHolder.InnerMember inner = holder.new InnerMember();
        inner.value = 7;
        s("inner.explicit", inner.tag());
        s("inner.outerValue", String.valueOf(inner.outerValue()));
        s("inner.simpleName", inner.getClass().getSimpleName());
        Object any = inner;
        p("inner.instanceOfInner", any instanceof InnerHolder.InnerMember);
        p("inner.instanceOfHolder", any instanceof InnerHolder);
        p("inner.instanceOfTag", any instanceof InnerTag);
        InnerHolder second = new Inner().new InnerHolder(9);
        s("inner.otherHolder", second.new InnerMember().tag());
        s("inner.firstUnchanged", inner.tag());
        s("inner.staticNested", String.valueOf(InnerHolder.StaticNested.make()));
        i("inner.fieldCount", inner.getClass().getDeclaredFields().length);
    }

    class InnerShadow {
        int value = 1;

        class InnerShadowed {
            int value = 2;

            String describe(int value) {
                return "param " + value + " field " + this.value + " outer " + InnerShadow.this.value;
            }

            int sameName() {
                return value;
            }
        }
    }

    static void shadowing() {
        InnerShadow shadow = new Inner().new InnerShadow();
        InnerShadow.InnerShadowed inner = shadow.new InnerShadowed();
        s("shadow.describe", inner.describe(3));
        i("shadow.sameName", inner.sameName());
        i("shadow.outer", shadow.value);
        inner.value = 20;
        i("shadow.changedField", inner.sameName());
        i("shadow.outerAfter", shadow.value);
    }

    static void localClasses() {
        class InnerLocalTag implements InnerTag {
            @Override
            public String tag() {
                return "local tag";
            }
        }

        InnerTag local = new InnerLocalTag();
        s("local.tag", local.tag());
        s("local.simpleName", local.getClass().getSimpleName());
        s("local.instanceOfTag", local instanceof InnerTag ? "yes" : "no");
        int multiplier = 3;
        class InnerScaled extends InnerBox {
            InnerScaled() {
                super("scaled");
            }

            String scaled() {
                return open() + multiplier;
            }
        }

        InnerScaled scaled = new InnerScaled();
        s("local.scaled", scaled.scaled());
        s("local.scaledOpen", scaled.open());
        String[] tags = new String[3];
        for (int k = 0; k < tags.length; k++) {
            int index = k;
            InnerTag perIteration = () -> "iteration " + index;
            tags[k] = perIteration.tag();
        }

        s("local.perIteration", Arrays.toString(tags));
    }

    static void localInBlock() {
        class InnerLocalTag {
            String tag() {
                return "local tag in block";
            }
        }

        s("local.blockTag", new InnerLocalTag().tag());
        {
            class InnerNestedTag {
                String tag() {
                    return "local tag in inner block";
                }
            }

            s("local.innerBlockTag", new InnerNestedTag().tag());
        }

        class InnerLocalBox extends InnerBox {
            InnerLocalBox() {
                super("localBox");
            }
        }

        s("local.boxTag", new InnerLocalTag().tag());
        s("local.box", new InnerLocalBox().open());
        i("local.count", 1);
    }

    static void anonymous() {
        InnerTag anonymous = new InnerTag() {
            @Override
            public String tag() {
                return "anonymous tag";
            }
        };

        s("anonymous.tag", anonymous.tag());
        s("anonymous.simpleName", anonymous.getClass().getSimpleName());
        Object anon = new Object() {
            @Override
            public String toString() {
                return "anonymous object";
            }
        };

        s("anonymous.toString", anon.toString());
        s("anonymous.equals", String.valueOf(anon.equals(anon)));
        Runnable run = new Runnable() {
            @Override
            public void run() {
                i("anonymous.run", 4);
            }
        };

        run.run();
        p("anonymous.isRunnable", run instanceof Runnable);
        p("anonymous.isNull", anonymous == null);
        InnerTag wrapped = wrap(new InnerTag() {
            @Override
            public String tag() {
                return "wrapped";
            }
        });

        s("anonymous.wrapped", wrapped.tag());
        try {
            InnerBox cast = (InnerBox) (Object) anonymous;
            s("anonymous.cast", cast.open());
        } catch (ClassCastException e) {
            err("anonymous.cast", e);
        }
    }

    static InnerTag wrap(InnerTag tag) {
        return () -> "<" + tag.tag() + ">";
    }

    static void captured() {
        int constant = 7;
        final int fixed = 8;
        final int[] counter = { 0 };
        InnerTag first = () -> "constant " + constant + " fixed " + fixed;
        s("captured.first", first.tag());
        counter[0]++;
        InnerTag second = () -> {
            counter[0]++;
            return "counter " + counter[0] + " constant " + constant;
        };

        s("captured.second", second.tag());
        s("captured.third", second.tag());
        i("captured.counter", counter[0]);
        String[] names = { "a", "b" };
        final String copy = names[0];
        names[1] = "c";
        InnerTag names2 = () -> copy + " " + names[1];
        s("captured.array", names2.tag());
        InnerBox box = new InnerBox("box");
        InnerTag viaBox = box::open;
        s("captured.methodRef", viaBox.tag());
        s("captured.format", String.format(Locale.ROOT, "%s%d", copy, counter[0]));
    }

    class InnerOuter {
        int depth = 1;
        String name = "outer";

        class InnerDepth {
            int depth = 2;

            int innerDepth() {
                return depth;
            }

            int outerDepth() {
                return InnerOuter.this.depth;
            }

            String describe() {
                return name + "/" + InnerOuter.this.name + " " + innerDepth() + " " + outerDepth();
            }

            void retag() {
                s("outer.retag", describe());
            }

            void probeRun() {
                InnerOuter.this.probe().run();
            }
        }

        Runnable probe() {
            return () -> s("capturedLambda", "lambda " + name + " " + depth);
        }
    }

    static void outerThis() {
        InnerOuter outer = new Inner().new InnerOuter();
        InnerOuter.InnerDepth inner = outer.new InnerDepth();
        s("outer.describe", inner.describe());
        i("outer.innerDepth", inner.innerDepth());
        i("outer.outerDepth", inner.outerDepth());
        outer.depth = 50;
        i("outer.afterChange", inner.outerDepth());
        i("outer.innerUnchanged", inner.innerDepth());
        inner.probeRun();
        outer.probe().run();
        s("outer.name", outer.name);
        Object any = inner;
        p("outer.instanceOfInner", any instanceof InnerOuter.InnerDepth);
        p("outer.instanceOfOuter", ((Object) inner) instanceof InnerOuter);
        inner.retag();
    }

    class InnerLevel {
        int level = 1;

        class InnerMiddle {
            int level = 2;

            class InnerLeaf {
                int level = 3;

                String describe() {
                    return "leaf " + level
                            + " middle " + InnerMiddle.this.level
                            + " outer " + InnerLevel.this.level;
                }
            }

            InnerLeaf leaf() {
                return new InnerLeaf();
            }
        }

        InnerMiddle middle() {
            return new InnerMiddle();
        }
    }

    static class InnerStaticOuter {
        static int count = 0;

        class InnerStaticMember {
            int value;

            String tag() {
                InnerStaticOuter.count++;
                return "inner of static outer " + InnerStaticOuter.count + " value " + value;
            }
        }

        InnerStaticMember make(int value) {
            InnerStaticMember inner = new InnerStaticMember();
            inner.value = value;
            return inner;
        }
    }

    static void nestedLevels() {
        InnerLevel root = new Inner().new InnerLevel();
        InnerLevel.InnerMiddle middle = root.new InnerMiddle();
        InnerLevel.InnerMiddle.InnerLeaf leaf = middle.leaf();
        s("levels.leaf", leaf.describe());
        s("levels.leafAgain", middle.leaf().describe());
        s("levels.middle", middle.getClass().getSimpleName());
        s("levels.leafClass", leaf.getClass().getSimpleName());
        p("levels.leafIsMiddleLeaf", leaf instanceof InnerLevel.InnerMiddle.InnerLeaf);
        InnerStaticOuter staticOuter = new InnerStaticOuter();
        s("levels.staticMember", staticOuter.make(1).tag());
        s("levels.staticMember2", staticOuter.make(2).tag());
        InnerStaticOuter.InnerStaticMember bare = staticOuter.new InnerStaticMember();
        s("levels.bare", bare.tag());
    }

    static void anonymousInLoop() {
        InnerTag[] tags = new InnerTag[3];
        for (int k = 0; k < tags.length; k++) {
            final int index = k;
            tags[k] = new InnerTag() {
                @Override
                public String tag() {
                    return "anonymous " + (index * 2);
                }
            };
        }

        for (int k = 0; k < tags.length; k++) {
            s("anonymousLoop." + k, tags[k].tag());
            p("anonymousLoop.instance" + k, tags[k] instanceof InnerTag);
        }

        s("anonymousLoop.firstClass", tags[0].getClass().getSimpleName());
        s("anonymousLoop.thirdClass", tags[2].getClass().getSimpleName());
        p("anonymousLoop.sameClass", tags[0].getClass() == tags[2].getClass());
    }

    static void nestedShapes() {
        InnerBox[] boxes = { new InnerBox("first"), new InnerBox("") };
        for (int k = 0; k < boxes.length; k++) {
            s("shapes.box" + k, boxes[k].open());
        }

        InnerBox[] built = new InnerBox[] { boxes[0], new InnerBox("second") };
        s("shapes.built", built[0].open() + built[1].open());
        p("shapes.instanceOfBox", built[0] instanceof InnerBox);
        p("shapes.instanceOfObject", ((Object) built) instanceof InnerBox[]);
        s("shapes.self", boxes[0].toString().startsWith("Inner") ? "starts" : "identity");
        s("shapes.nestedName", built.getClass().getSimpleName());
        i("shapes.length", built.length);
        s("shapes.empty", boxes[1].name.length() + " " + boxes[1].open());
        p("shapes.nullElement", ((Object) built[1]) == null);
    }
}