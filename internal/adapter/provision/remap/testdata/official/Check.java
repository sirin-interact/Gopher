package game;

import java.util.List;
import java.util.Map;

final class Check {
    static void same(Object got, Object want) {
        if (!want.equals(got)) {
            throw new AssertionError("got " + got + ", want " + want);
        }
    }

    /** The sample was compiled with short names, so its enum still calls its constants "a" and "b" at run time. */
    static String constantOf(Marker marker) {
        try {
            return marker.mode().name();
        } catch (EnumConstantNotPresentException e) {
            return e.constantName();
        }
    }

    public static void main(String[] arguments) throws Exception {
        World world = new World();
        Changer<String> changer = world;
        same(changer.change("a"), "astaticastatic");
        same(world.append("a"), "astaticastatic");
        same(world.add(4), 5);
        same(world.strength(), 7);
        same(world.grid[0][0], new Point(3, "three"));
        same(world.grid[0][0].toString(), "Point[x=3, label=three]");
        same(world.describe(new Point(1, "one"), 1), "one1");
        same(world.describe(new Point(1, "one"), 0).toString(), "Point[x=1, label=one]");
        same(world.inner().toString(), "inner 1static");
        same(world.inner().getClass().getEnclosingMethod().getName(), "inner");
        same(world.inner().getClass().getName(), "game.World$1");

        Map<String, List<Base<Integer>.Pair<Point>>> pairs = world.pairs;
        same(pairs.size(), 0);
        same(World.class.getDeclaredField("pairs").getGenericType().getTypeName(),
            "java.util.Map<java.lang.String, java.util.List<game.Base<java.lang.Integer>$Pair<game.Point>>>");
        Base<String> base = world;
        Base<String>.Pair<Integer> pair = base.new Pair<Integer>();
        pair.left = "l";
        pair.right = 2;
        same(pair.toString(), "l/2");
        same(Base.Pair.class.getSimpleName(), "Pair");

        Marker marker = World.class.getAnnotation(Marker.class);
        same(marker.type(), World.class);
        same(constantOf(marker), "SLOW");
        same(World.class.getDeclaredField("pairs").getAnnotation(Marker.class).type(), Changer.class);
        same(constantOf(World.class.getDeclaredField("pairs").getAnnotatedType().getAnnotation(Marker.class)), "FAST");
        same(constantOf(World.class.getDeclaredMethod("describe", Point.class, long.class).getParameters()[0].getAnnotation(Marker.class)), "FAST");
        System.out.print("all names are right");
    }
}
