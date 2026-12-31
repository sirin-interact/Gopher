package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.patch;
import static gopher.value.Check.same;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.gen.AttrMod;
import gopher.gen.AttrState;
import gopher.value.attribute.AttributeValues;
import gopher.value.attribute.HostAttribute;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import gopher.value.persistent.DataContainer;
import gopher.value.profile.Profiles;
import java.io.IOException;
import java.net.URI;
import java.util.ArrayList;
import java.util.List;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.tags.ItemTagType;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.profile.PlayerTextures;

/** Data of plugins, profiles, attributes and damage. */
@SuppressWarnings("deprecation")
final class DataChecks {
    private static final NamespacedKey KEY = new NamespacedKey("plugin", "key");

    private DataChecks() {}

    private static <P, C> void stored(String expected, PersistentDataType<P, C> type, C value) {
        List<Compound> changes = new ArrayList<>();
        PersistentDataContainer container = DataContainer.of(Compound.EMPTY).onChange(changes::add);
        container.set(KEY, type, value);
        same("{\"plugin:key\":" + expected + "}", Snbt.print(changes.getLast()));
        holds(container.has(KEY, type) && container.has(KEY), "it has no value");
        Object read = container.get(KEY, type);
        holds(Objects.deepEquals(value, read), "expected " + value + ", got " + read);
        PersistentDataContainer copy = container.getAdapterContext().newPersistentDataContainer();
        container.copyTo(copy, true);
        same(container, copy);
        container.remove(KEY);
        holds(container.isEmpty() && changes.size() == 2, "it was not removed");
    }

    public static void everyTypeOfDataIsStored() {
        stored("1b", PersistentDataType.BYTE, (byte) 1);
        stored("2s", PersistentDataType.SHORT, (short) 2);
        stored("3", PersistentDataType.INTEGER, 3);
        stored("4L", PersistentDataType.LONG, 4L);
        stored("1.5f", PersistentDataType.FLOAT, 1.5f);
        stored("2.5d", PersistentDataType.DOUBLE, 2.5);
        stored("1b", PersistentDataType.BOOLEAN, true);
        stored("\"text\"", PersistentDataType.STRING, "text");
        stored("[B;1B,2B]", PersistentDataType.BYTE_ARRAY, new byte[] {1, 2});
        stored("[I;1,2]", PersistentDataType.INTEGER_ARRAY, new int[] {1, 2});
        stored("[L;1L]", PersistentDataType.LONG_ARRAY, new long[] {1});
        stored("[\"a\",\"b\"]", PersistentDataType.LIST.strings(), List.of("a", "b"));
        stored("[1,2]", PersistentDataType.LIST.integers(), List.of(1, 2));
        stored("[]", PersistentDataType.LIST.integers(), List.of());
        PersistentDataContainer inner = DataContainer.of(Compound.of("a:b", 1));
        stored("{\"a:b\":1}", PersistentDataType.TAG_CONTAINER, inner);
        stored("[{\"a:b\":1},{}]", PersistentDataType.LIST.dataContainers(),
                List.of(inner, DataContainer.of(Compound.EMPTY)));
        stored("[{\"a:b\":1}]", PersistentDataType.TAG_CONTAINER_ARRAY, new PersistentDataContainer[] {inner});
    }

    public static void wrongTypesAreNamed() {
        PersistentDataContainer container = DataContainer.of(Compound.of("plugin:key", "text"));
        holds(!container.has(KEY, PersistentDataType.INTEGER), "text is no number");
        fails(IllegalArgumentException.class, () -> container.get(KEY, PersistentDataType.INTEGER));
        same("x", container.getOrDefault(new NamespacedKey("plugin", "none"), PersistentDataType.STRING, "x"));
        same(Set.of(KEY), container.getKeys());
    }

    public static void dataTravelsAsBytes() throws IOException {
        PersistentDataContainer container = DataContainer.of((Compound) Snbt.parse("{'a:b':1,'c:d':[x,y]}"));
        PersistentDataContainer read = DataContainer.of(Compound.of("e:f", 1));
        read.readFromBytes(container.serializeToBytes(), false);
        same(3, read.getKeys().size());
        read.readFromBytes(container.serializeToBytes());
        same(container, read);
        same(container.serializeToBytes().length, container.getSize());
        fails(IOException.class, () -> {
            try {
                read.readFromBytes(new byte[] {1, 2, 3});
            } catch (IOException e) {
                throw sneaky(e);
            }
        });
    }

    @SuppressWarnings("unchecked")
    private static <E extends Throwable> RuntimeException sneaky(Throwable e) throws E {
        throw (E) e;
    }

    public static void itemsKeepDataNextToOtherCustomData() {
        ItemStack stack = Bukkit.getItemFactory().createItemStack("stone[custom_data={other:1b}]");
        stack.editMeta(meta -> {
            meta.getPersistentDataContainer().set(KEY, PersistentDataType.STRING, "x");
            meta.setDisplayName("n");
        });
        patch("{'minecraft:custom_data':{other:1b,PublicBukkitValues:{'plugin:key':x}},"
                + "'minecraft:custom_name':{text:'',extra:[n]}}", stack);
        same("x", stack.getPersistentDataContainer().get(KEY, PersistentDataType.STRING));
        ItemMeta meta = stack.getItemMeta();
        meta.getPersistentDataContainer().remove(KEY);
        holds(!stack.getItemMeta().equals(meta), "the change is lost");
        stack.setItemMeta(meta);
        patch("{'minecraft:custom_data':{other:1b},'minecraft:custom_name':{text:'',extra:[n]}}", stack);
    }

    public static void firstVersionOfTheApiSeesTheSameData() {
        ItemMeta meta = new ItemStack(Material.STONE).getItemMeta();
        meta.getCustomTagContainer().setCustomTag(KEY, ItemTagType.INTEGER, 5);
        same(5, meta.getPersistentDataContainer().get(KEY, PersistentDataType.INTEGER));
        same(5, meta.getCustomTagContainer().getCustomTag(KEY, ItemTagType.INTEGER));
        var nested = meta.getCustomTagContainer().getAdapterContext().newTagContainer();
        nested.setCustomTag(KEY, ItemTagType.STRING, "in");
        meta.getCustomTagContainer().setCustomTag(KEY, ItemTagType.TAG_CONTAINER, nested);
        same("in", meta.getCustomTagContainer().getCustomTag(KEY, ItemTagType.TAG_CONTAINER)
                .getCustomTag(KEY, ItemTagType.STRING));
    }

    public static void profilesHoldTextures() throws IOException {
        PlayerProfile profile = Bukkit.createProfileExact(new UUID(1, 2), "Alice");
        holds(profile.isComplete() && !profile.hasTextures(), "complete");
        PlayerTextures textures = profile.getTextures();
        textures.setSkin(URI.create("http://textures.minecraft.net/texture/abc").toURL(), PlayerTextures.SkinModel.SLIM);
        profile.setTextures(textures);
        same(PlayerTextures.SkinModel.SLIM, profile.getTextures().getSkinModel());
        same("http://textures.minecraft.net/texture/abc", profile.getTextures().getSkin().toString());
        PlayerProfile copy = profile.clone();
        same(profile, copy);
        copy.getProperties().clear();
        holds(!copy.hasTextures() && profile.hasTextures(), "the copy is not independent");
        profile.setProperty(new ProfileProperty("a", "b", "c"));
        same(profile, Profiles.fromWire(Profiles.toWire(profile)));
        PlayerProfile byName = Bukkit.createProfile("Bob");
        holds(!byName.isComplete() && byName.completeFromCache(false), "offline ids follow from the name");
        same(Profiles.offlineId("Bob"), byName.getId());
        fails(IllegalArgumentException.class, () -> Bukkit.createProfile(null, ""));
    }

    public static void emptyAttributesCanGainAndLoseModifiers() {
        List<HostAttribute> changes = new ArrayList<>();
        HostAttribute first = AttributeValues.of(Attribute.ARMOR, 4, changes::add);
        HostAttribute second = AttributeValues.of(Attribute.ARMOR, 4, changes::add);
        AttrState empty = new AttrState(4, 4, List.of());
        NamespacedKey key = new NamespacedKey("a", "guard");
        AttributeModifier guard = new AttributeModifier(key, 2, AttributeModifier.Operation.ADD_NUMBER);
        first.load(empty);
        first.removeModifier(key);
        same(null, first.getModifier(key));
        holds(first.getModifiers().isEmpty(), "starts empty");
        same(0, changes.size());

        first.addTransientModifier(guard);
        same(6.0, first.getValue());
        same(empty, second.store());
        same(1, changes.size());
        first.load(empty);
        same(empty, first.store());
        same(null, first.getModifier(key));
        first.addModifier(guard);
        same(new AttrMod("a:guard", 2, 0, false), first.store().mods().getFirst());
        first.removeModifier(guard);
        first.removeModifier(guard);
        same(empty, first.store());
        same(3, changes.size());
        first.setBaseValue(3);
        same(3.0, first.getValue());
        same(4, changes.size());
    }

    public static void readingANumberBeforeItsModifiers() {
        HostAttribute loaded = AttributeValues.of(Attribute.ARMOR, 0, ignored -> {});
        List<AttrMod> mods = new ArrayList<>(List.of(new AttrMod("a:add", 2, 0, false),
                new AttrMod("a:share", 0.5, 1, true), new AttrMod("a:factor", 1, 2, false)));
        loaded.load(new AttrState(4, 18, mods));
        mods.clear();
        same(18.0, loaded.getValue());
        loaded.setBaseValue(2);
        same(12.0, loaded.getValue());
        AttrState before = loaded.store();
        same(3, before.mods().size());
        NamespacedKey key = new NamespacedKey("a", "share");
        same(0.5, loaded.getModifier(key).getAmount());
        loaded.removeModifier(key);
        same(8.0, loaded.getValue());
        same(3, before.mods().size());
        same(2, loaded.getModifiers().size());
        loaded.load(before);
        same(12.0, loaded.getValue());
        same(3, loaded.getModifiers().size());
        same(before, loaded.store());
    }

    public static void defaultAttributesFollowTheEntityAndAttributeKeys() {
        NamespacedKey missing = new NamespacedKey("test", "not_an_entity");
        same(null, AttributeValues.usual(missing, Attribute.MAX_HEALTH));
        holds(!AttributeValues.hasDefaults(missing), "unknown type");
        Check.needsPack();
        NamespacedKey player = new NamespacedKey("minecraft", "player");
        holds(AttributeValues.hasDefaults(player), "player defaults");
        same(20.0, AttributeValues.usual(player, Attribute.MAX_HEALTH));
        same(1.0, AttributeValues.usual(NamespacedKey.minecraft("player"), Attribute.ATTACK_DAMAGE));
        var defaults = AttributeValues.defaults(player);
        same(20.0, defaults.getAttribute(Attribute.MAX_HEALTH).getBaseValue());
        fails(UnsupportedOperationException.class, () -> defaults.getAttribute(Attribute.MAX_HEALTH).setBaseValue(3));
        same(20.0, AttributeValues.usual(player, Attribute.MAX_HEALTH));
    }

    public static void attributesAreCalculatedLikeInTheGame() {
        List<HostAttribute> changes = new ArrayList<>();
        HostAttribute instance = AttributeValues.of(Attribute.ARMOR, 4, changes::add);
        instance.addModifier(new AttributeModifier(new NamespacedKey("a", "add"), 2,
                AttributeModifier.Operation.ADD_NUMBER));
        instance.addModifier(new AttributeModifier(new NamespacedKey("a", "share"), 0.5,
                AttributeModifier.Operation.ADD_SCALAR));
        instance.addModifier(new AttributeModifier(new NamespacedKey("a", "factor"), 1,
                AttributeModifier.Operation.MULTIPLY_SCALAR_1));
        same(18.0, instance.getValue());
        same(3, changes.size());
        AttrState state = instance.store();
        same(new AttrState(4, 18, List.of(new AttrMod("a:add", 2, 0, false), new AttrMod("a:share", 0.5, 1, false),
                new AttrMod("a:factor", 1, 2, false))), state);
        HostAttribute loaded = AttributeValues.of(Attribute.ARMOR, 0, changes::add);
        loaded.load(state);
        same(18.0, loaded.getValue());
        same(3, changes.size());
        instance.removeModifier(new NamespacedKey("a", "factor"));
        same(9.0, instance.getValue());
        instance.addTransientModifier(new AttributeModifier(new NamespacedKey("a", "factor"), 1,
                AttributeModifier.Operation.ADD_NUMBER));
        same(new AttrMod("a:factor", 1, 0, true), instance.store().mods().getLast());
        instance.removeModifier(new NamespacedKey("a", "factor"));
        instance.addModifier(new AttributeModifier(new NamespacedKey("a", "factor"), 1,
                AttributeModifier.Operation.ADD_NUMBER));
        same(new AttrMod("a:factor", 1, 0, false), instance.store().mods().getLast());
    }

    public static void damageSourcesAreBuilt() {
        DamageSource source = DamageSource.builder(DamageType.LAVA).build();
        same(DamageType.LAVA, source.getDamageType());
        holds(!source.isIndirect() && source.getCausingEntity() == null, "nobody did it");
        same(source, DamageSource.builder(DamageType.LAVA).build());
    }
}
