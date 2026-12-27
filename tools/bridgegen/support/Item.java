package gopher.gen;

/** An item stack. id is -1 for an empty one, patch is network NBT and has length zero for default components. */
public record Item(int id, int count, byte[] patch) {
    public static final Item EMPTY = new Item(-1, 0, new byte[0]);
}
