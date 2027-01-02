package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import com.google.gson.JsonElement;
import gopher.live.Live;
import gopher.live.world.state.BlockStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.block.HostBlockData;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.meta.Metas;
import gopher.value.nbt.Compound;
import gopher.value.storage.StackStorage;
import gopher.value.text.Texts;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.logging.Level;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextColor;
import org.bukkit.NamespacedKey;
import org.bukkit.block.BlockState;
import org.bukkit.block.Skull;
import org.bukkit.block.data.BlockData;
import org.bukkit.craftbukkit.inventory.CraftItemStack;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;

/** Turns values of the API into those of the official classes and back. They meet in their stored form. */
public final class Bridges {
    private static final MethodHandle OFFICIAL_FORM = here("handleOf", Object.class);
    private static final MethodHandle OFFICIAL_PROFILE = here("profileOf", ItemMeta.class);
    private static final MethodHandle HEAD_PROFILE = here("profileOf", BlockState.class);
    private static final String PROFILE = "profile";
    /** Components about which somebody has been told. */
    private static final Set<String> UNREADABLE = ConcurrentHashMap.newKeySet();
    private static volatile Ops ops;

    private Bridges() {}

    private static MethodHandle here(String name, Class<?> of) {
        try {
            return MethodHandles.lookup().findStatic(Bridges.class, name, MethodType.methodType(Object.class, of));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    public static Object toTag(Compound compound) {
        return Tags.toTag(compound);
    }

    public static Compound fromTag(Object tag) {
        return (Compound) Tags.fromTag(tag);
    }

    /** Operations that also know the entries of data packs. They remember what they have looked up. */
    private static Object ops() {
        Object access = Internals.hollow().data().access;
        Ops known = ops;
        if (known == null || known.access != access) {
            known = new Ops(access, call(access, "createSerializationContext", constant(type("nbt.NbtOps"), "INSTANCE")));
            ops = known;
        }
        return known.ops;
    }

    private record Ops(Object access, Object ops) {}

    static JsonElement toJson(Object codec, Object value) {
        Object json = call(Internals.hollow().data().access, "createSerializationContext",
                constant(Official.named("com.mojang.serialization.JsonOps"), "INSTANCE"));
        return (JsonElement) call(call(codec, "encodeStart", json, value), "getOrThrow");
    }

    static Object parse(Object codec, Object tag) {
        return call(call(codec, "parse", ops(), tag), "getOrThrow");
    }

    private static Object store(Object codec, Object value) {
        return call(call(codec, "encodeStart", ops(), value), "getOrThrow");
    }

    public static List<Object> copyItems(List<? extends ItemStack> items) {
        List<Object> copies = new ArrayList<>(items.size());
        for (ItemStack item : items) {
            copies.add(toOfficial(item));
        }
        return copies;
    }

    public static Object toOfficial(ItemStack stack) {
        return read(stack).official();
    }

    /** What the game makes of a stack, and the components that it cannot read, such as a cooldown of no time in a saved item. */
    record Reading(Object official, Compound hidden) {}

    static Reading read(ItemStack stack) {
        Class<?> stackType = type("world.item.ItemStack");
        if (stack == null || stack.isEmpty()) {
            return new Reading(constant(stackType, "EMPTY"), Compound.EMPTY);
        }
        HostStack host = Stacks.unwrap(stack);
        Compound components = host.patch();
        Compound hidden = Compound.EMPTY;
        Object patch;
        try {
            patch = patchOf(components);
        } catch (RuntimeException e) {
            hidden = unreadable(components);
            for (String name : hidden.entries().keySet()) {
                components = components.without(name);
            }
            patch = patchOf(components);
        }
        Object kind = call(constant(type("core.registries.BuiltInRegistries"), "ITEM"), "byId", host.kind().id());
        return new Reading(create(stackType, call(kind, "builtInRegistryHolder"), host.getAmount(), patch), hidden);
    }

    private static Object patchOf(Compound components) {
        Class<?> patches = type("core.component.DataComponentPatch");
        return components.isEmpty() ? constant(patches, "EMPTY") : parse(constant(patches, "CODEC"), toTag(components));
    }

    /** Asks the game about each component alone. */
    private static Compound unreadable(Compound components) {
        Compound.Builder found = Compound.builder();
        components.forEach((name, value) -> {
            try {
                patchOf(Compound.of(name, value));
            } catch (RuntimeException e) {
                found.put(name, value);
                if (UNREADABLE.add(name)) {
                    Live.logger().log(Level.WARNING, "An item has a " + name + " that the code of Minecraft refuses (" + e.getMessage()
                            + "). The item keeps it, but plugins that look into the server see the item without it");
                }
            }
        });
        return found.build();
    }

    public static ItemMeta metaOf(Object stack) {
        return fromOfficial(stack).getItemMeta();
    }

    public static void setProfile(Object skull, Object profile) {
        Metas.profile((ItemMeta) skull, profile);
    }

    /** The profile of a head, which some plugins only know as that of an account. */
    static Object storedProfile(Object profile) {
        Class<?> type = type("world.item.component.ResolvableProfile");
        Object whole = type.isInstance(profile) ? profile : callStatic(type, "createResolved", profile);
        return Tags.fromTag(store(constant(type, "CODEC"), whole));
    }

    static Object profileOf(ItemMeta skull) {
        return officialProfile(Metas.patchOf(skull).get("minecraft:profile"));
    }

    static Object profileOf(BlockState skull) {
        return officialProfile(BlockStates.tileOf(skull).get(PROFILE));
    }

    private static Object officialProfile(Object stored) {
        return stored == null ? null : parse(constant(type("world.item.component.ResolvableProfile"), "CODEC"),
                Tags.toTag(stored));
    }

    /** Every stack of the API is one of ours inside. */
    public static Object same(ItemStack stack) {
        return Stacks.unwrap(stack);
    }

    /** Unwrap the API's delegate before looking for an existing handle. */
    public static Object liveHandle(ItemStack stack) {
        return handleOf(Stacks.unwrap(stack));
    }

    public static Object copy(ItemStack stack) {
        return Stacks.unwrap(stack).clone();
    }

    /** The official form that belongs to this very stack. Changes of either show in the other. */
    public static Object handleOf(Object stack) {
        if (!(stack instanceof HostStack host)) {
            return toOfficial((ItemStack) stack);
        }
        if (host.twin() instanceof StackTwin twin) {
            return twin.official;
        }
        return host.isEmpty() ? toOfficial(host) : StackTwin.of(host, read(host)).official;
    }

    /** Reads a field, unless it is one that would hold the official form of something. */
    static MethodHandle readerOf(Class<?> owner, String field, MethodHandle reader) {
        MethodHandle form = switch (field) {
            case "handle" -> CraftItemStack.class == owner ? OFFICIAL_FORM : null;
            case PROFILE -> SkullMeta.class.isAssignableFrom(owner) ? OFFICIAL_PROFILE : Skull.class.isAssignableFrom(owner) ? HEAD_PROFILE : null;
            default -> null;
        };
        return form == null ? reader : form.asType(reader.type());
    }

    /** For stacks that a plugin makes by the constructor. They are only as good as those of the API. */
    public static void fill(Object stack, ItemStack like) {
        Official.set(stack, "craftDelegate", like.clone());
    }

    /** The counterpart of handleOf. */
    public static HostStack mirror(Object official) {
        HostStack stack = fromOfficial(official);
        if (!stack.isEmpty()) {
            StackTwin.of(stack, new Reading(official, Compound.EMPTY));
        }
        return stack;
    }

    /** An item as it is saved, which may come from an older version. */
    public static HostStack saved(Object numbers, Object tag) {
        return StackStorage.fromTag(fromTag(tag));
    }

    public static HostStack fromOfficial(Object stack) {
        return fromOfficial(stack, Compound.EMPTY);
    }

    /** Puts back what the game could not read, unless somebody has given the stack another value for it. */
    static HostStack fromOfficial(Object stack, Compound hidden) {
        if ((boolean) call(stack, "isEmpty")) {
            return Stacks.empty();
        }
        int id = (int) call(constant(type("core.registries.BuiltInRegistries"), "ITEM"), "getId", call(stack, "getItem"));
        Object patch = call(stack, "getComponentsPatch");
        Compound components = (boolean) call(patch, "isEmpty")
                ? Compound.EMPTY : fromTag(store(constant(type("core.component.DataComponentPatch"), "CODEC"), patch));
        for (Map.Entry<String, Object> lost : hidden.entries().entrySet()) {
            if (!components.has(lost.getKey()) && !components.has('!' + lost.getKey())) {
                components = components.with(lost.getKey(), lost.getValue());
            }
        }
        return Stacks.of(id, (int) call(stack, "getCount"), components);
    }

    private static Object textCodec() {
        return constant(type("network.chat.ComponentSerialization"), "TRUSTED_CONTEXT_FREE_STREAM_CODEC");
    }

    public static Object toOfficial(Component text) {
        if (text == null) {
            return null;
        }
        ByteBuf bytes = Unpooled.wrappedBuffer(Texts.toBytes(text));
        try {
            return call(textCodec(), "decode", bytes);
        } finally {
            bytes.release();
        }
    }

    public static Component fromOfficialText(Object text) {
        if (text == null) {
            return null;
        }
        ByteBuf bytes = Unpooled.buffer();
        try {
            call(textCodec(), "encode", bytes, text);
            byte[] array = new byte[bytes.readableBytes()];
            bytes.readBytes(array);
            return Texts.fromBytes(array);
        } finally {
            bytes.release();
        }
    }

    public static Object toOfficial(Key key) {
        return key == null ? null : callStatic(type("resources.Identifier"), "fromNamespaceAndPath", key.namespace(), key.value());
    }

    public static Key fromOfficialKey(Object key) {
        return key == null ? null : Key.key((String) call(key, "getNamespace"), (String) call(key, "getPath"));
    }

    public static Object toOfficial(NamespacedKey key) {
        return toOfficial((Key) key);
    }

    public static NamespacedKey fromOfficialNamespacedKey(Object key) {
        return key == null ? null : new NamespacedKey((String) call(key, "getNamespace"), (String) call(key, "getPath"));
    }

    static BlockData fromOfficialState(Object state) {
        return BlockForms.of((int) call(constant(type("world.level.block.Block"), "BLOCK_STATE_REGISTRY"), "getId", state));
    }

    static EquipmentSlot fromOfficialSlot(Object slot) {
        return switch (slot.toString().toUpperCase(Locale.ROOT)) {
            case "MAINHAND" -> EquipmentSlot.HAND;
            case "OFFHAND" -> EquipmentSlot.OFF_HAND;
            case String name -> EquipmentSlot.valueOf(name);
        };
    }

    static Object toOfficial(BlockData data) {
        return toOfficialState(((HostBlockData) data).state());
    }

    static Object toOfficialState(int state) {
        Object known = States.KNOWN[state];
        if (known == null) {
            known = States.KNOWN[state] = call(constant(type("world.level.block.Block"), "BLOCK_STATE_REGISTRY"), "byId", state);
        }
        return known;
    }

    /** The official states by their numbers, which are the same as ours. */
    private static final class States {
        private static final Object[] KNOWN = new Object[Values.current().blocks().states().count()];
    }

    /** The colour of a team, which must not have others than these. */
    public static Object toOfficialTeamColor(NamedTextColor color) {
        return color == null ? null
                : constant(type("world.scores.TeamColor"), color.toString().toUpperCase(Locale.ROOT));
    }

    public static Object toOfficialTeamColor(TextColor color) {
        return color == null ? null : toOfficialTeamColor(NamedTextColor.nearestTo(color));
    }

    public static Object toOfficial(EquipmentSlot slot) {
        String name = switch (slot) {
            case HAND -> "MAINHAND";
            case OFF_HAND -> "OFFHAND";
            default -> slot.name();
        };
        return constant(type("world.entity.EquipmentSlot"), name);
    }
}
