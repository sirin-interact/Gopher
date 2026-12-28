package gopher.value.nbt;

/** Data that is not valid NBT, or not what its place asks for. */
public final class NbtException extends IllegalArgumentException {
    public NbtException(String message) {
        super(message);
    }
}
