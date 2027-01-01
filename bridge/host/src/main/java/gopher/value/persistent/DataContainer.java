package gopher.value.persistent;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.function.Consumer;
import java.util.function.Supplier;
import net.kyori.adventure.key.Key;
import org.bukkit.NamespacedKey;
import org.bukkit.persistence.ListPersistentDataType;
import org.bukkit.persistence.PersistentDataAdapterContext;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;

/** Data that plugins attach to items, entities, chunks and worlds, kept in the form it has on disk. */
public abstract class DataContainer implements PersistentDataContainer, PersistentDataAdapterContext {
    /** The key under which holders keep the data of plugins. */
    public static final String STORED = "PublicBukkitValues";
    private static final String CLASS = "org.bukkit.craftbukkit.persistence.CraftPersistentDataContainer";

    /** Replaced by every change, so reading never copies anything. */
    private Compound content = Compound.EMPTY;
    private Consumer<Compound> onChange;
    private Supplier<Compound> owner;

    public static void install(HostContext context) {
        context.synthesizer().register(ClassSpec.named(CLASS).extending(DataContainer.class.getName()));
    }

    public static DataContainer of(Compound stored) {
        DataContainer container = HostContext.current().synthesizer().create(CLASS);
        container.content = stored;
        return container;
    }

    /** Tells the owner about every change, with the new content. */
    public DataContainer onChange(Consumer<Compound> onChange) {
        this.onChange = onChange;
        return this;
    }

    /** Others may change the same data. From now on the owner is asked for it. */
    public DataContainer follow(Supplier<Compound> owner) {
        this.owner = owner;
        return this;
    }

    private Compound content() {
        if (owner != null) {
            content = owner.get();
        }
        return content;
    }

    private void replace(Compound changed) {
        if (onChange != null) {
            onChange.accept(changed);
        }
        content = changed;
    }

    public Compound toNbt() {
        return content();
    }

    public void replaceAll(Compound entries) {
        replace(entries);
    }

    public void putAll(Compound entries) {
        replace(Compound.builder().putAll(content()).putAll(entries).build());
    }

    @Override
    public <P, C> void set(NamespacedKey key, PersistentDataType<P, C> type, C value) {
        requireArguments(key, type);
        if (value == null) {
            throw new IllegalArgumentException("the value for " + key + " is null");
        }
        replace(content().with(key.toString(), store(type.toPrimitive(value, this))));
    }

    private static void requireArguments(NamespacedKey key, PersistentDataType<?, ?> type) {
        if (key == null || type == null) {
            throw new IllegalArgumentException("key and type must not be null");
        }
    }

    @Override
    public void remove(NamespacedKey key) {
        if (content().has(key.toString())) {
            replace(content().without(key.toString()));
        }
    }

    @Override
    public <P, C> boolean has(NamespacedKey key, PersistentDataType<P, C> type) {
        requireArguments(key, type);
        Object stored = content().get(key.toString());
        return stored != null && matches(type, stored);
    }

    @Override
    public boolean has(NamespacedKey key) {
        return content().has(key.toString());
    }

    @Override
    public <P, C> C get(NamespacedKey key, PersistentDataType<P, C> type) {
        requireArguments(key, type);
        Object stored = content().get(key.toString());
        if (stored == null) {
            return null;
        }
        if (!matches(type, stored)) {
            throw new IllegalArgumentException("the value of " + key + " is " + stored.getClass().getSimpleName()
                    + " and cannot be read as " + type.getPrimitiveType().getSimpleName());
        }
        return type.fromPrimitive(type.getPrimitiveType().cast(load(type, stored)), this);
    }

    @Override
    public <P, C> C getOrDefault(NamespacedKey key, PersistentDataType<P, C> type, C absent) {
        C value = get(key, type);
        return value == null ? absent : value;
    }

    private static Object store(Object primitive) {
        return switch (primitive) {
            case byte[] bytes -> bytes.clone();
            case int[] ints -> ints.clone();
            case long[] longs -> longs.clone();
            case DataContainer container -> container.toNbt();
            case PersistentDataContainer[] containers -> storeAll(List.of(containers));
            case List<?> list -> storeAll(list);
            case String text -> text;
            case Number number when isPrimitive(number) -> number;
            case Object other -> throw new IllegalArgumentException(
                    other.getClass().getName() + " cannot be stored in a data container");
        };
    }

    private static boolean isPrimitive(Number number) {
        return number instanceof Integer || number instanceof Byte || number instanceof Long || number instanceof Double
                || number instanceof Float || number instanceof Short;
    }

    private static List<Object> storeAll(List<?> elements) {
        List<Object> stored = new ArrayList<>(elements.size());
        elements.forEach(element -> stored.add(store(element)));
        return Collections.unmodifiableList(stored);
    }

    private static boolean matches(PersistentDataType<?, ?> type, Object stored) {
        Class<?> primitive = type.getPrimitiveType();
        if (type instanceof ListPersistentDataType<?, ?> list) {
            return stored instanceof List<?> elements
                    && elements.stream().allMatch(element -> matches(list.elementType(), element));
        }
        if (primitive == PersistentDataContainer[].class) {
            return stored instanceof List<?> elements && elements.stream().allMatch(Compound.class::isInstance);
        }
        return primitive == PersistentDataContainer.class ? stored instanceof Compound : primitive.isInstance(stored);
    }

    private static Object load(PersistentDataType<?, ?> type, Object stored) {
        return switch (stored) {
            case byte[] bytes -> bytes.clone();
            case int[] ints -> ints.clone();
            case long[] longs -> longs.clone();
            case Compound compound -> of(compound);
            case List<?> elements when type instanceof ListPersistentDataType<?, ?> list ->
                    elements.stream().map(element -> load(list.elementType(), element)).toList();
            case List<?> elements ->
                    elements.stream().map(element -> of((Compound) element)).toArray(PersistentDataContainer[]::new);
            default -> stored;
        };
    }

    @Override
    public PersistentDataType<?, ?> getPrimitiveStorageType(Key key) {
        return switch (content().get(key.asString())) {
            case Byte ignored -> PersistentDataType.BYTE;
            case Short ignored -> PersistentDataType.SHORT;
            case Integer ignored -> PersistentDataType.INTEGER;
            case Long ignored -> PersistentDataType.LONG;
            case Float ignored -> PersistentDataType.FLOAT;
            case Double ignored -> PersistentDataType.DOUBLE;
            case String ignored -> PersistentDataType.STRING;
            case byte[] ignored -> PersistentDataType.BYTE_ARRAY;
            case int[] ignored -> PersistentDataType.INTEGER_ARRAY;
            case long[] ignored -> PersistentDataType.LONG_ARRAY;
            case Compound ignored -> PersistentDataType.TAG_CONTAINER;
            case null, default -> null;
        };
    }

    @Override
    public Set<NamespacedKey> getKeys() {
        Set<NamespacedKey> keys = new HashSet<>();
        for (String name : content().entries().keySet()) {
            NamespacedKey key = NamespacedKey.fromString(name);
            if (key != null) {
                keys.add(key);
            }
        }
        return keys;
    }

    @Override
    public boolean isEmpty() {
        return content().isEmpty();
    }

    @Override
    public int getSize() {
        return NbtWriter.file(toNbt()).length;
    }

    @Override
    public void copyTo(PersistentDataContainer target, boolean replace) {
        DataContainer other = (DataContainer) target;
        Compound weaker = replace ? other.content() : content();
        Compound stronger = replace ? content() : other.content();
        other.replace(Compound.builder().putAll(weaker).putAll(stronger).build());
    }

    @Override
    public PersistentDataAdapterContext getAdapterContext() {
        return this;
    }

    @Override
    public PersistentDataContainer newPersistentDataContainer() {
        return of(Compound.EMPTY);
    }

    @Override
    public byte[] serializeToBytes() {
        return NbtWriter.file(toNbt());
    }

    @Override
    public void readFromBytes(byte[] bytes, boolean clear) throws IOException {
        Compound read;
        try {
            read = NbtReader.file(bytes);
        } catch (NbtException e) {
            throw new IOException("not the content of a data container", e);
        }
        replace(clear ? read : Compound.builder().putAll(content()).putAll(read).build());
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof DataContainer container && toNbt().equals(container.toNbt());
    }

    @Override
    public int hashCode() {
        return Nbt.hash(toNbt());
    }

    @Override
    public String toString() {
        return toNbt().toString();
    }
}
