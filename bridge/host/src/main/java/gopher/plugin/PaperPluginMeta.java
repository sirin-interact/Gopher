package gopher.plugin;

import gopher.boot.HostContext;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.io.InputStream;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionDefault;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginLoadOrder;
import org.yaml.snakeyaml.DumperOptions;
import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.constructor.SafeConstructor;
import org.yaml.snakeyaml.error.YAMLException;
import org.yaml.snakeyaml.nodes.Tag;
import org.yaml.snakeyaml.representer.Representer;
import org.yaml.snakeyaml.resolver.Resolver;

/** The content of a paper-plugin.yml. */
public abstract class PaperPluginMeta implements PluginMeta {
    static final String CLASS_NAME = "gopher.impl.PaperPluginMeta";
    private static final String NAME_PATTERN = "[A-Za-z0-9_.-]+";

    /** Where another plugin stands in the load order. */
    enum Order { BEFORE, AFTER, OMIT }

    record Dependency(String name, Order order, boolean required, boolean joinsClasspath) {}

    private Map<?, ?> content;
    private List<Dependency> server;
    private List<Dependency> bootstrap;

    /** Numbers and dates stay text, or version 2.10 would become 2.1. */
    private static final class TextResolver extends Resolver {
        @Override
        protected void addImplicitResolvers() {
            addImplicitResolver(Tag.BOOL, BOOL, "yYnNtTfFoO");
            addImplicitResolver(Tag.MERGE, MERGE, "<");
            addImplicitResolver(Tag.NULL, NULL, "~nN\0");
            addImplicitResolver(Tag.NULL, EMPTY, null);
        }
    }

    private static Yaml yaml() {
        DumperOptions unused = new DumperOptions();
        return new Yaml(new SafeConstructor(new LoaderOptions()), new Representer(unused), unused, new TextResolver());
    }

    static PaperPluginMeta read(InputStream in) throws InvalidDescriptionException {
        PaperPluginMeta meta = HostContext.current().synthesizer().create(CLASS_NAME);
        try {
            if (!(yaml().load(in) instanceof Map<?, ?> content)) {
                throw new InvalidDescriptionException("paper-plugin.yml is empty");
            }
            meta.content = content;
        } catch (YAMLException e) {
            throw new InvalidDescriptionException(e, "paper-plugin.yml is not valid YAML");
        }
        for (String required : List.of("name", "version", "main", "api-version")) {
            if (meta.text(required) == null) {
                throw new InvalidDescriptionException("paper-plugin.yml has no " + required);
            }
        }
        if (!meta.getName().matches(NAME_PATTERN)) {
            throw new InvalidDescriptionException("plugin name '" + meta.getName() + "' contains invalid characters");
        }
        if (!(meta.content.get("dependencies") instanceof Map<?, ?> map)) {
            meta.server = meta.formerDependencies(false);
            meta.bootstrap = meta.formerDependencies(true);
            return meta;
        }
        meta.server = dependencies(map.get("server"));
        meta.bootstrap = dependencies(map.get("bootstrap"));
        return meta;
    }

    /** Until 1.19.4 there was one list for both stages, and the order was named apart from it. */
    private List<Dependency> formerDependencies(boolean forBootstrap) {
        Map<String, Dependency> found = new LinkedHashMap<>();
        formerEntries("dependencies", forBootstrap).forEach((name, settings) -> found.put(name,
                new Dependency(name, Order.OMIT, !Boolean.FALSE.equals(settings.get("required")), true)));
        Map.of("load-after", Order.BEFORE, "load-before", Order.AFTER).forEach((key, order) ->
                formerEntries(key, forBootstrap).keySet().forEach(name -> {
                    Dependency known = found.getOrDefault(name, new Dependency(name, order, false, false));
                    found.put(name, new Dependency(name, order, known.required(), known.joinsClasspath()));
                }));
        return List.copyOf(found.values());
    }

    private Map<String, Map<?, ?>> formerEntries(String key, boolean forBootstrap) {
        Map<String, Map<?, ?>> entries = new LinkedHashMap<>();
        if (content.get(key) instanceof List<?> list) {
            for (Object entry : list) {
                if (entry instanceof Map<?, ?> settings && settings.get("name") != null
                        && Boolean.TRUE.equals(settings.get("bootstrap")) == forBootstrap) {
                    entries.put(settings.get("name").toString(), settings);
                }
            }
        }
        return entries;
    }

    private static List<Dependency> dependencies(Object section) throws InvalidDescriptionException {
        if (!(section instanceof Map<?, ?> entries)) {
            return List.of();
        }
        List<Dependency> result = new ArrayList<>();
        for (Map.Entry<?, ?> entry : entries.entrySet()) {
            Map<?, ?> settings = entry.getValue() instanceof Map<?, ?> map ? map : Map.of();
            Object load = settings.get("load");
            Order order;
            try {
                order = load == null ? Order.OMIT : Order.valueOf(load.toString().toUpperCase(Locale.ROOT));
            } catch (IllegalArgumentException e) {
                throw new InvalidDescriptionException(e, "dependency " + entry.getKey() + " has an unknown load order");
            }
            result.add(new Dependency(entry.getKey().toString(), order,
                    !Boolean.FALSE.equals(settings.get("required")),
                    !Boolean.FALSE.equals(settings.get("join-classpath"))));
        }
        return List.copyOf(result);
    }

    private String text(String key) {
        Object value = content.get(key);
        return value == null ? null : value.toString();
    }

    private List<String> texts(String key) {
        return switch (content.get(key)) {
            case null -> List.of();
            case List<?> list -> list.stream().map(String::valueOf).toList();
            case Object single -> List.of(single.toString());
        };
    }

    List<Dependency> serverDependencies() {
        return server;
    }

    List<Dependency> bootstrapDependencies() {
        return bootstrap;
    }

    String loader() {
        return text("loader");
    }

    String bootstrapper() {
        return text("bootstrapper");
    }

    boolean hasOpenClassLoader() {
        return Boolean.TRUE.equals(content.get("has-open-classloader"));
    }

    @Override
    public String getName() {
        return text("name");
    }

    @Override
    public String getMainClass() {
        return text("main");
    }

    @Override
    public String getVersion() {
        return text("version");
    }

    @Override
    public String getAPIVersion() {
        return text("api-version");
    }

    @Override
    public String getLoggerPrefix() {
        return text("prefix");
    }

    @Override
    public String getDescription() {
        return text("description");
    }

    @Override
    public String getWebsite() {
        return text("website");
    }

    @Override
    public PluginLoadOrder getLoadOrder() {
        return "STARTUP".equalsIgnoreCase(text("load")) ? PluginLoadOrder.STARTUP : PluginLoadOrder.POSTWORLD;
    }

    @Override
    public List<String> getPluginDependencies() {
        return server.stream().filter(Dependency::required).map(Dependency::name).toList();
    }

    @Override
    public List<String> getPluginSoftDependencies() {
        return server.stream().filter(dependency -> !dependency.required()).map(Dependency::name).toList();
    }

    @Override
    public List<String> getLoadBeforePlugins() {
        return server.stream().filter(dependency -> dependency.order() == Order.AFTER).map(Dependency::name).toList();
    }

    @Override
    public List<String> getProvidedPlugins() {
        return texts("provides");
    }

    @Override
    public List<String> getAuthors() {
        List<String> authors = new ArrayList<>(texts("author"));
        authors.addAll(texts("authors"));
        return List.copyOf(authors);
    }

    @Override
    public List<String> getContributors() {
        return texts("contributors");
    }

    @Override
    public List<Permission> getPermissions() {
        return content.get("permissions") instanceof Map<?, ?> nodes
                ? Permission.loadPermissions(nodes, "Permission node '%s' is invalid", getPermissionDefault())
                : List.of();
    }

    @Override
    public PermissionDefault getPermissionDefault() {
        PermissionDefault value = text("defaultPerm") == null ? null : PermissionDefault.getByName(text("defaultPerm"));
        return value == null ? PermissionDefault.OP : value;
    }
}
