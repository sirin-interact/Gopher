package gopher.live.progress;

import gopher.gen.AdvancementFile;
import gopher.gen.AdvancementInfo;
import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.NamespacedKey;
import org.bukkit.advancement.Advancement;

/** The advancements of the core that plugins have asked for. */
public final class Advancements {
    private final Map<String, HostAdvancement> known = new ConcurrentHashMap<>();

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(HostAdvancement.CLASS).extending(HostAdvancement.class.getName()));
        synthesizer.register(ClassSpec.named(HostProgress.CLASS).extending(HostProgress.class.getName()));
    }

    /** The advancement with this name, or null. */
    public Advancement byName(String name) {
        HostAdvancement advancement = known.get(name);
        if (advancement == null) {
            AdvancementInfo info = Live.core().advancementGet(name);
            if (info != null) {
                advancement = known.computeIfAbsent(name, ignored -> HostAdvancement.of(name));
                advancement.describe(info);
            }
        }
        return advancement;
    }

    /** One that exists, which is described when somebody wants to know more than its name. */
    public Advancement named(String name) {
        return known.computeIfAbsent(name, HostAdvancement::of);
    }

    public List<Advancement> named(Collection<String> names) {
        List<Advancement> list = new ArrayList<>(names.size());
        names.forEach(name -> list.add(named(name)));
        return list;
    }

    public Iterator<Advancement> all() {
        return named(Live.core().advancementList()).iterator();
    }

    /** The data was read again. */
    public void renew() {
        known.values().forEach(HostAdvancement::renew);
    }

    /** The files are those of a datapack. */
    public List<Advancement> add(Map<String, String> files) {
        List<AdvancementFile> list = new ArrayList<>(files.size());
        files.forEach((name, json) -> list.add(new AdvancementFile(name, Objects.requireNonNull(json, "advancement"))));
        try {
            Live.core().advancementAdd(list);
        } catch (OpException e) {
            if (e.code == Err.ARGUMENT) {
                throw new IllegalArgumentException(e.getMessage(), e);
            }
            throw e;
        }
        files.keySet().forEach(known::remove);
        return named(files.keySet());
    }

    public Advancement add(NamespacedKey key, String json) {
        return add(Map.of(key.toString(), json)).getFirst();
    }

    /** Works for what a plugin has added. */
    public boolean remove(NamespacedKey key) {
        known.remove(key.toString());
        return Live.core().advancementRemove(key.toString());
    }
}
