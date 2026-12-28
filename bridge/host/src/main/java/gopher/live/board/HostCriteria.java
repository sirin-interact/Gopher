package gopher.live.board;

import gopher.boot.HostContext;
import java.util.Set;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.RenderType;

/** What an objective counts, known by its name alone. */
public abstract class HostCriteria implements Criteria {
    static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftCriteria";
    private static final String HEALTH = "health";
    private static final Set<String> FIXED = Set.of(HEALTH, "food", "air", "armor", "xp", "level");

    private String name;

    /** Plugins may count for themselves under any name. */
    public static HostCriteria of(String name) {
        HostCriteria criteria = HostContext.current().synthesizer().create(CLASS);
        criteria.name = name;
        return criteria;
    }

    @Override
    public String getName() {
        return name;
    }

    @Override
    public boolean isReadOnly() {
        return FIXED.contains(name);
    }

    @Override
    public RenderType getDefaultRenderType() {
        return name.equals(HEALTH) ? RenderType.HEARTS : RenderType.INTEGER;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof Criteria criteria && criteria.getName().equals(name);
    }

    @Override
    public int hashCode() {
        return name.hashCode();
    }

    @Override
    public String toString() {
        return name;
    }
}
