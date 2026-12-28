package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import gopher.gen.Item;
import gopher.value.block.HostBlockData;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.util.Locale;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.NamespacedKey;
import org.bukkit.block.data.BlockData;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** Turns values of the API into those of the official classes and back. They meet in their stored form. */
public final class Bridges {
    private Bridges() {}

    public static Object toTag(Compound compound) {
        return callStatic(type("nbt.NbtIo"), "read", new DataInputStream(new ByteArrayInputStream(NbtWriter.file(compound))));
    }

    public static Compound fromTag(Object tag) {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        callStatic(type("nbt.NbtIo"), "write", tag, new DataOutputStream(bytes));
        return NbtReader.file(bytes.toByteArray());
    }

    /** Operations that also know the entries of data packs. */
    private static Object ops() {
        return call(Internals.hollow().data().access, "createSerializationContext", constant(type("nbt.NbtOps"), "INSTANCE"));
    }

    private static Object parse(Object codec, Object tag) {
        return call(call(codec, "parse", ops(), tag), "getOrThrow");
    }

    private static Object store(Object codec, Object value) {
        return call(call(codec, "encodeStart", ops(), value), "getOrThrow");
    }

    public static Object toOfficial(ItemStack stack) {
        Class<?> stackType = type("world.item.ItemStack");
        if (stack == null || stack.isEmpty()) {
            return constant(stackType, "EMPTY");
        }
        HostStack host = Stacks.unwrap(stack);
        Object kind = call(constant(type("core.registries.BuiltInRegistries"), "ITEM"), "byId", host.kind().id());
        Class<?> patches = type("core.component.DataComponentPatch");
        Object patch = host.patch().isEmpty()
                ? constant(patches, "EMPTY") : parse(constant(patches, "CODEC"), toTag(host.patch()));
        return create(stackType, call(kind, "builtInRegistryHolder"), host.getAmount(), patch);
    }

    public static Object copy(ItemStack stack) {
        return Stacks.unwrap(stack).clone();
    }

    public static ItemStack fromOfficial(Object stack) {
        if ((boolean) call(stack, "isEmpty")) {
            return Stacks.empty();
        }
        int id = (int) call(constant(type("core.registries.BuiltInRegistries"), "ITEM"), "getId", call(stack, "getItem"));
        Object patch = store(constant(type("core.component.DataComponentPatch"), "CODEC"), call(stack, "getComponentsPatch"));
        return Stacks.fromWire(new Item(id, (int) call(stack, "getCount"), NbtWriter.network(fromTag(patch))));
    }

    private static Object textCodec() {
        return constant(type("network.chat.ComponentSerialization"), "TRUSTED_CONTEXT_FREE_STREAM_CODEC");
    }

    public static Object toOfficial(Component text) {
        if (text == null) {
            return null;
        }
        return call(textCodec(), "decode", Unpooled.wrappedBuffer(Texts.toBytes(text)));
    }

    public static Component fromOfficialText(Object text) {
        if (text == null) {
            return null;
        }
        ByteBuf bytes = Unpooled.buffer();
        call(textCodec(), "encode", bytes, text);
        byte[] array = new byte[bytes.readableBytes()];
        bytes.readBytes(array);
        return Texts.fromBytes(array);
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

    static Object toOfficial(BlockData data) {
        return call(constant(type("world.level.block.Block"), "BLOCK_STATE_REGISTRY"), "byId", ((HostBlockData) data).state());
    }

    /** The colour of a team, which must not have others than these. */
    public static Object toOfficialTeamColor(NamedTextColor color) {
        return color == null ? null
                : constant(type("world.scores.TeamColor"), color.toString().toUpperCase(Locale.ROOT));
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
