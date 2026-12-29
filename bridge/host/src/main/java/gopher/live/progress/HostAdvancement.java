package gopher.live.progress;

import gopher.boot.HostContext;
import gopher.gen.AdvancementInfo;
import gopher.gen.AnyOf;
import gopher.live.Live;
import gopher.value.text.Texts;
import io.papermc.paper.advancement.AdvancementDisplay;
import java.util.Collection;
import java.util.Collections;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.advancement.Advancement;
import org.bukkit.advancement.AdvancementRequirement;
import org.bukkit.advancement.AdvancementRequirements;

/** An advancement of the core. What it is never changes, only which others are below it. */
public abstract class HostAdvancement implements Advancement {
    static final String CLASS = "org.bukkit.craftbukkit.advancement.CraftAdvancement";

    private record Requirement(List<String> criteria) implements AdvancementRequirement {
        @Override
        public List<String> getRequiredCriteria() {
            return criteria;
        }

        @Override
        public boolean isStrict() {
            return criteria.size() == 1;
        }
    }

    private record Requirements(List<AdvancementRequirement> all) implements AdvancementRequirements {
        @Override
        public List<AdvancementRequirement> getRequirements() {
            return all;
        }
    }

    private String name;
    private NamespacedKey key;
    private volatile AdvancementInfo info;
    private volatile boolean stale;
    private HostDisplay display;

    static HostAdvancement of(String name) {
        HostAdvancement advancement = HostContext.current().synthesizer().create(CLASS);
        advancement.name = name;
        advancement.key = NamespacedKey.fromString(name);
        return advancement;
    }

    void describe(AdvancementInfo info) {
        this.info = info;
    }

    void renew() {
        stale = true;
    }

    /** One that is gone stays as it was seen last. */
    private AdvancementInfo info(boolean fresh) {
        AdvancementInfo known = info;
        if (known == null || fresh || stale) {
            stale = false;
            AdvancementInfo now = Live.core().advancementGet(name);
            if (now != null) {
                info = known = now;
            } else if (known == null) {
                known = new AdvancementInfo(name, "", List.of(), List.of(), List.of(), Texts.toBytes(Component.text(name)), null);
            }
        }
        return known;
    }

    String name() {
        return name;
    }

    List<String> criteria() {
        return info(false).criteria();
    }

    @Override
    public NamespacedKey getKey() {
        return key;
    }

    @Override
    public Collection<String> getCriteria() {
        return Collections.unmodifiableList(criteria());
    }

    @Override
    public AdvancementRequirements getRequirements() {
        return new Requirements(info(false).needs().stream().map(AnyOf::criteria).<AdvancementRequirement>map(Requirement::new).toList());
    }

    @Override
    public AdvancementDisplay getDisplay() {
        AdvancementInfo known = info(false);
        if (display == null && known.look() != null) {
            display = new HostDisplay(known.look(), Texts.fromBytes(known.name()));
        }
        return display;
    }

    @Override
    public Component displayName() {
        return Texts.fromBytes(info(false).name());
    }

    @Override
    public Advancement getParent() {
        String parent = info(false).parent();
        return parent.isEmpty() ? null : Live.advancements().byName(parent);
    }

    @Override
    public Collection<Advancement> getChildren() {
        return Collections.unmodifiableList(Live.advancements().named(info(true).children()));
    }

    @Override
    public Advancement getRoot() {
        Advancement root = this;
        for (Advancement above = getParent(); above != null; above = above.getParent()) {
            root = above;
        }
        return root;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostAdvancement advancement && advancement.name.equals(name);
    }

    @Override
    public int hashCode() {
        return name.hashCode();
    }

    @Override
    public String toString() {
        return "CraftAdvancement{" + name + '}';
    }
}
