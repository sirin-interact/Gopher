package gopher.value.meta;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.value.AliasedClasses;
import gopher.value.item.ItemKind;
import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;
import java.util.function.UnaryOperator;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;

/** Makes the right kind of meta for an item. */
public final class Metas {
    private static final String CUSTOM_DATA = "minecraft:custom_data";
    /** Builders of heads look for the class and its field by their names on a real server. */
    private static final String OFFICIAL_SKULL = "org.bukkit.craftbukkit.inventory.CraftMetaSkull";
    public static final String PROFILE = "net.minecraft.world.item.component.ResolvableProfile";
    private static final Map<Class<?>, Supplier<Object>> FACTORIES = new ConcurrentHashMap<>();

    private static volatile UnaryOperator<Object> profiles;

    private Metas() {}

    public static void registerSerialization() {
        MetaStorage.registerSerialization();
        if (hasInternals()) {
            implementation(SkullMeta.class);
        }
    }

    /** Whether there are the classes of the official server, which some plugins look into. */
    public static boolean hasInternals() {
        return HostContext.current().synthesizer().exists(PROFILE);
    }

    public static HostMeta of(ItemKind kind, Compound patch) {
        Class<? extends ItemMeta> type = kind.metaType();
        Supplier<Object> factory = FACTORIES.get(type);
        if (factory == null) {
            factory = HostContext.current().synthesizer().factory(implementation(type));
            FACTORIES.put(type, factory);
        }
        HostMeta meta = (HostMeta) factory.get();
        meta.fill(kind, patch);
        return meta;
    }

    private static Class<?> implementation(Class<? extends ItemMeta> type) {
        HostContext context = HostContext.current();
        boolean isOfficial = type == SkullMeta.class && hasInternals();
        String leaf = isOfficial ? OFFICIAL_SKULL : "gopher.impl.meta." + type.getSimpleName();
        if (!context.loader().generates(leaf)) {
            ClassSpec spec = ClassSpec.named(leaf + "Base").extending(HostMeta.class.getName())
                    .traits(MetaKinds.traitsOf(type));
            AliasedClasses.delegate(context, type == ItemMeta.class ? spec : spec.implementing(
                    MetaKinds.interfacesOf(type).stream().map(Class::getName).toArray(String[]::new)),
                    leaf, MetaStorage.Stored.class, isOfficial ? PROFILE : Object.class.getName(), MetaKinds.fieldsOf(type));
        }
        return context.synthesizer().load(leaf);
    }

    /** Whoever knows the profiles of the official server says how to store them. */
    public static void readProfiles(UnaryOperator<Object> reader) {
        profiles = reader;
    }

    /** How a profile of the official server is stored. */
    public static Object profile(Object official) {
        return profiles == null ? null : profiles.apply(official);
    }

    public static void profile(ItemMeta skull, Object official) {
        ((HostMeta) skull).set("profile", official == null ? null : profile(official));
    }

    /** All components of a meta. */
    public static Compound patchOf(ItemMeta meta) {
        return ((HostMeta) meta).patch();
    }

    /** Whether items of this type accept the meta. */
    public static boolean fits(ItemMeta meta, ItemKind kind) {
        return ((HostMeta) meta).fits(kind);
    }

    /** The components of any meta, without those that only make sense for another type of item. */
    public static Compound patchFor(ItemKind kind, ItemMeta meta) {
        HostMeta host = (HostMeta) meta;
        Compound patch = host.patch();
        Class<? extends ItemMeta> wanted = kind.metaType();
        if (host.kind().metaType() == wanted) {
            return patch;
        }
        for (String component : MetaKinds.foreignTo(wanted, host.kind().metaType())) {
            patch = patch.without(component);
        }
        return patch;
    }

    /** What plugins have attached to a stack with these components. */
    public static Compound pluginData(Compound patch) {
        Compound data = patch.compound(CUSTOM_DATA);
        Compound stored = data == null ? null : data.compound(DataContainer.STORED);
        return stored == null ? Compound.EMPTY : stored;
    }

    public static Compound withPluginData(Compound patch, Compound content) {
        Compound data = patch.compound(CUSTOM_DATA) instanceof Compound known ? known : Compound.EMPTY;
        Compound changed = content.isEmpty()
                ? data.without(DataContainer.STORED) : data.with(DataContainer.STORED, content);
        return changed.isEmpty() ? patch.without(CUSTOM_DATA) : patch.with(CUSTOM_DATA, changed);
    }
}
