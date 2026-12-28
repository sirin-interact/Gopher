package gopher.live;

/** Something whose state the core keeps as named NBT values. An empty compound stands for what it does not have. */
public interface Fields {
    Object field(String name);

    void field(String name, Object value);
}
