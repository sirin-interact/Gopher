package gopher.plugin;

import com.google.gson.JsonArray;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import gopher.boot.HostContext;
import gopher.boot.pack.Datapack;
import gopher.boot.pack.Pack;
import gopher.boot.registry.RegistryCatalog;
import gopher.gen.Discovery;
import gopher.gen.PackInfo;
import gopher.nms.BuiltIns;
import gopher.plugin.LifecycleTypes.Step;
import gopher.value.Values;
import gopher.value.data.RegistryValues;
import io.papermc.paper.datapack.DatapackRegistrar;
import io.papermc.paper.plugin.lifecycle.event.registrar.Registrar;
import io.papermc.paper.plugin.lifecycle.event.registrar.RegistrarEvent;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryBuilder;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.event.RegistryComposeEvent;
import io.papermc.paper.registry.event.RegistryEntryAddEvent;
import io.papermc.paper.registry.event.RegistryFactory;
import io.papermc.paper.registry.event.WritableRegistry;
import io.papermc.paper.registry.holder.RegistryHolder;
import io.papermc.paper.registry.set.RegistryHolderSetBuilder;
import io.papermc.paper.registry.tag.Tag;
import io.papermc.paper.registry.tag.TagKey;
import io.papermc.paper.tag.PostFlattenTagRegistrar;
import io.papermc.paper.tag.PreFlattenTagRegistrar;
import io.papermc.paper.tag.TagEntry;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.SortedMap;
import java.util.TreeMap;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.logging.Level;
import java.util.logging.Logger;
import net.kyori.adventure.key.Key;

/**
 * What bootstrappers change before there is a game: they bring datapacks along, add entries to registries or change them,
 * and fill tags. All of it ends up as files that lie on top of those of the datapacks.
 */
@SuppressWarnings({"rawtypes", "unchecked"})
public final class EarlyChanges {
    private static final String TAG = "#";

    private final HostContext context;
    private final Logger logger;
    private final SortedMap<String, byte[]> files = new TreeMap<>();
    private byte[] below = new byte[0];

    EarlyChanges(HostContext context) {
        this.context = context;
        logger = context.logger();
    }

    public record DiscoveryEvent(DatapackRegistrar registrar) implements RegistrarEvent<DatapackRegistrar> {}

    public Discovery discover(List<PackInfo> known) {
        DatapackShelf shelf = new DatapackShelf(known, logger);
        LifecycleTypes.fireDiscovery(plugin -> new DiscoveryEvent(shelf.of(plugin)));
        BuiltIns added = BuiltIns.discover();
        if (!added.blocks().isEmpty() || !added.items().isEmpty()) {
            Values.extend(added.blocks(), added.items());
            ((RegistryCatalog) RegistryAccess.registryAccess()).renewBuiltIns();
            logger.info("Plugins added " + added.blocks().size() + " blocks and " + added.items().size() + " items");
        }
        return new Discovery(shelf.added(), shelf.gone(), !LifecycleTypes.wanted(Step.values()).isEmpty(),
                added.blocks(), added.items());
    }

    /** With again, everything has been done by an earlier host, and the handlers only run for what they do besides. */
    public byte[] compose(byte[] bundle, boolean again) {
        below = bundle;
        settleUnless(again);
        // The registries of the game itself, such as items, have their tags before others are filled. Plugins rely on that.
        fillTags(false, again);
        for (RegistryKey<?> registry : LifecycleTypes.wanted(Step.ADD, Step.COMPOSE)) {
            if (!pack().isData(path(registry))) {
                logger.warning("Plugins cannot change the registry " + registry.key() + " in Gopher");
                continue;
            }
            new Entries(registry, again).run();
        }
        settleUnless(again);
        fillTags(true, again);
        return again || files.isEmpty() ? new byte[0] : Datapack.bundle(files);
    }

    /** For all registries that datapacks fill, or for all others. */
    private void fillTags(boolean data, boolean again) {
        for (Step step : List.of(Step.TAGS, Step.FLAT_TAGS)) {
            for (RegistryKey<?> registry : LifecycleTypes.wanted(step)) {
                if (pack().isData(path(registry)) == data) {
                    Lines tags = new Lines(registry);
                    LifecycleTypes.fire(step, registry, new TagsEvent(step == Step.TAGS ? new Unresolved(tags) : new Resolved(tags)));
                    tags.write();
                }
            }
            settleUnless(again);
        }
    }

    private void settleUnless(boolean again) {
        if (!again) {
            settle();
        }
    }

    /** Makes everything visible that has been changed so far. */
    private void settle() {
        List<byte[]> bundles = new ArrayList<>();
        if (below.length > 0) {
            bundles.add(below);
        }
        if (!files.isEmpty()) {
            bundles.add(Datapack.bundle(files));
        }
        pack().begin(bundles);
        Values.current().shapes().vocabulary().renew();
        ((RegistryCatalog) RegistryAccess.registryAccess()).renew();
    }

    private Pack pack() {
        return context.pack();
    }

    private static String path(RegistryKey<?> registry) {
        return registry.key().value();
    }

    private void write(String path, JsonObject content) {
        files.put(path, content.toString().getBytes(StandardCharsets.UTF_8));
    }

    /** Its interface does not exist in older versions of the API, so nothing else may name the class. */
    private static Object factoryOfNewerVersions() {
        return new Factory();
    }

    public static final class Factory implements RegistryFactory {
        @Override
        public Tag getOrCreateTag(TagKey tag) {
            return RegistryCatalog.tag(tag);
        }

        @Override
        public RegistryHolder.Reference getOrCreateReferenceHolder(TypedKey key) {
            return (RegistryHolder.Reference) RegistryValues.holder(key.registryKey(), key.key().asString());
        }

        @Override
        public RegistryHolder.Inlined createInlinedHolder(RegistryKey registry, Consumer content) {
            return (RegistryHolder.Inlined) RegistryValues.inlined(registry, content);
        }

        @Override
        public RegistryHolderSetBuilder createSetBuilder(RegistryKey registry) {
            return (RegistryHolderSetBuilder) RegistryValues.holders(registry);
        }
    }

    public record AddEvent(TypedKey key, RegistryBuilder builder) implements RegistryEntryAddEvent {
        @Override
        public RegistryKey registryKey() {
            return key.registryKey();
        }

        @Override
        public Tag getOrCreateTag(TagKey tag) {
            return RegistryCatalog.tag(tag);
        }

        @Override
        public RegistryFactory factory() {
            return (RegistryFactory) factoryOfNewerVersions();
        }
    }

    public record ComposeEvent(RegistryKey registryKey, WritableRegistry registry) implements RegistryComposeEvent {
        @Override
        public Tag getOrCreateTag(TagKey tag) {
            return RegistryCatalog.tag(tag);
        }

        @Override
        public RegistryFactory factory() {
            return (RegistryFactory) factoryOfNewerVersions();
        }
    }

    /** One registry while plugins change it. */
    public final class Entries implements WritableRegistry {
        private final RegistryKey<?> registry;
        private final boolean again;
        private final Set<String> names;
        private boolean open = true;

        Entries(RegistryKey<?> registry, boolean again) {
            this.registry = registry;
            this.again = again;
            names = new LinkedHashSet<>(pack().keys(path(registry)));
        }

        void run() {
            for (String name : names) {
                TypedKey<?> key = TypedKey.create((RegistryKey) registry, Key.key(name));
                AddEvent event = LifecycleTypes.fireAdd(key,
                        () -> new AddEvent(key, (RegistryBuilder) RegistryValues.builderOf(key)));
                if (event != null) {
                    change(key, event.builder);
                }
            }
            LifecycleTypes.fire(Step.COMPOSE, registry, new ComposeEvent(registry, this));
            open = false;
        }

        private void change(TypedKey<?> key, Object builder) {
            JsonObject changes;
            try {
                changes = RegistryValues.changes(builder, key);
            } catch (RuntimeException e) {
                logger.log(Level.SEVERE, key.key() + " in " + registry.key() + " stays as it was", e);
                return;
            }
            if (changes.isEmpty()) {
                return;
            }
            JsonObject entry = pack().element(path(registry), key.key().asString());
            changes.entrySet().forEach(field -> {
                if (field.getValue().isJsonNull()) {
                    entry.remove(field.getKey());
                } else {
                    entry.add(field.getKey(), field.getValue());
                }
            });
            write(Pack.path(path(registry), key.key().asString()), entry);
        }

        @Override
        public void registerWith(TypedKey key, Consumer content) {
            String name = key.key().asString();
            if (!open) {
                throw new IllegalStateException("It is too late to add " + name + " to " + registry.key());
            }
            if (!key.registryKey().equals(registry)) {
                throw new IllegalArgumentException(name + " belongs to " + key.registryKey().key());
            }
            if (names.contains(name) && !again) {
                throw new IllegalArgumentException(registry.key() + " already has " + name);
            }
            Object builder = RegistryValues.fill(registry, content);
            LifecycleTypes.fireAdd(key, () -> new AddEvent(key, (RegistryBuilder) builder));
            write(Pack.path(path(registry), name), RegistryValues.changes(builder, null));
            names.add(name);
        }
    }

    public record TagsEvent(Registrar registrar, Cause cause) implements ReloadableRegistrarEvent<Registrar> {
        TagsEvent(Registrar registrar) {
            this(registrar, Cause.INITIAL);
        }
    }

    /** The tags of one registry while plugins change them. */
    private final class Lines {
        private final RegistryKey<?> registry;
        private final Map<String, List<Pack.Line>> lines = new LinkedHashMap<>();
        private final Map<String, List<Pack.Line>> added = new LinkedHashMap<>();
        private final Set<String> replaced = new LinkedHashSet<>();

        Lines(RegistryKey<?> registry) {
            this.registry = registry;
            lines.putAll(pack().lines(path(registry)));
        }

        void add(String tag, List<Pack.Line> more) {
            lines.merge(tag, more, Lines::joined);
            added.merge(tag, more, Lines::joined);
        }

        void set(String tag, List<Pack.Line> now) {
            lines.put(tag, now);
            added.put(tag, now);
            replaced.add(tag);
        }

        private static List<Pack.Line> joined(List<Pack.Line> one, List<Pack.Line> other) {
            List<Pack.Line> all = new ArrayList<>(one);
            all.addAll(other);
            return all;
        }

        void write() {
            added.forEach((name, content) -> {
                String path = Pack.path("tags/" + path(registry), name);
                byte[] earlier = replaced.contains(name) ? null : files.get(path);
                JsonObject tag = new JsonObject();
                if (earlier != null) {
                    tag = JsonParser.parseString(new String(earlier, StandardCharsets.UTF_8)).getAsJsonObject();
                } else {
                    tag.addProperty("replace", replaced.contains(name));
                    tag.add("values", new JsonArray());
                }
                JsonArray values = tag.getAsJsonArray("values");
                content.forEach(line -> values.add(json(line)));
                EarlyChanges.this.write(path, tag);
            });
        }

        private static JsonObject json(Pack.Line line) {
            JsonObject value = new JsonObject();
            value.addProperty("id", line.name());
            value.addProperty("required", line.required());
            return value;
        }
    }

    private static String name(TagKey<?> tag) {
        return tag.key().asString();
    }

    private static <V> Map<TagKey, V> named(RegistryKey registry, Map<String, List<Pack.Line>> lines,
            Function<String, V> content) {
        Map<TagKey, V> tags = new LinkedHashMap<>();
        lines.keySet().forEach(tag -> tags.put(TagKey.create(registry, Key.key(tag)), content.apply(tag)));
        return tags;
    }

    public record Unresolved(Lines lines) implements PreFlattenTagRegistrar {
        @Override
        public RegistryKey registryKey() {
            return lines.registry;
        }

        @Override
        public Map getAllTags() {
            return named(registryKey(), lines.lines, this::entries);
        }

        @Override
        public boolean hasTag(TagKey tag) {
            return lines.lines.containsKey(name(tag));
        }

        @Override
        public List getTag(TagKey tag) {
            return entries(name(tag));
        }

        private List<TagEntry> entries(String tag) {
            List<TagEntry> entries = new ArrayList<>();
            for (Pack.Line line : lines.lines.getOrDefault(tag, List.of())) {
                entries.add(line.name().startsWith(TAG)
                        ? TagEntry.tagEntry(TagKey.create(registryKey(), Key.key(line.name().substring(1))), line.required())
                        : TagEntry.valueEntry(TypedKey.create(registryKey(), Key.key(line.name())), line.required()));
            }
            return entries;
        }

        private static List<Pack.Line> read(Collection<TagEntry> entries) {
            return entries.stream().map(entry ->
                    new Pack.Line((entry.isTag() ? TAG : "") + entry.key().asString(), entry.isRequired())).toList();
        }

        @Override
        public void addToTag(TagKey tag, Collection entries) {
            lines.add(name(tag), read(entries));
        }

        @Override
        public void setTag(TagKey tag, Collection entries) {
            lines.set(name(tag), read(entries));
        }
    }

    public record Resolved(Lines lines, Map<String, Set<String>> members) implements PostFlattenTagRegistrar {
        Resolved(Lines lines) {
            this(lines, new LinkedHashMap<>(HostContext.current().pack().tags(path(lines.registry))));
        }

        @Override
        public RegistryKey registryKey() {
            return lines.registry;
        }

        @Override
        public Map getAllTags() {
            return named(registryKey(), lines.lines, this::keys);
        }

        @Override
        public boolean hasTag(TagKey tag) {
            return members.containsKey(name(tag));
        }

        @Override
        public Collection getTag(TagKey tag) {
            return keys(name(tag));
        }

        private Collection<TypedKey> keys(String tag) {
            List<TypedKey> keys = new ArrayList<>();
            members.getOrDefault(tag, Set.of()).forEach(entry -> keys.add(TypedKey.create(registryKey(), Key.key(entry))));
            return keys;
        }

        private void put(String tag, Collection<TypedKey> keys, boolean set) {
            Set<String> now = new LinkedHashSet<>(set ? Set.of() : members.getOrDefault(tag, Set.of()));
            List<Pack.Line> more = keys.stream().map(key -> new Pack.Line(key.key().asString(), true)).toList();
            more.forEach(line -> now.add(line.name()));
            members.put(tag, now);
            if (set) {
                lines.set(tag, more);
            } else {
                lines.add(tag, more);
            }
        }

        @Override
        public void addToTag(TagKey tag, Collection keys) {
            put(name(tag), keys, false);
        }

        @Override
        public void setTag(TagKey tag, Collection keys) {
            put(name(tag), keys, true);
        }
    }
}
