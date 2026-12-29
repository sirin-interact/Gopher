package gopher.nms;

/** What plugins call on the listener of a login. The login itself is the work of the core. */
public final class Logins {
    private Logins() {}

    /** A real server asks its plugins here whether the player may join. The core does that once it knows him. */
    public static Object approve(Object listener, Object profile) {
        return profile;
    }

    /** A plugin vouches for a player, so nobody asks him for an account. */
    public static void admit(Object listener, Object profile) {
        Internals.hollow().playerConnection(Official.get(listener, "connection")).admit(profile);
    }

    public static void refuse(Object listener, String reason) {
        Official.call(listener, "disconnect", ChatTexts.one(reason));
    }
}
