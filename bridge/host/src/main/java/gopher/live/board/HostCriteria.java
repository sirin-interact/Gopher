package gopher.live.board;

import gopher.boot.HostContext;
import java.lang.reflect.Field;
import java.util.AbstractMap;
import java.util.LinkedHashMap;
import java.util.Map;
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

    /** All that the API has constants for. They are looked up late, because the first of them already needs this class. */
    public static Map<String, Criteria> known() {
        return new AbstractMap<>() {
            @Override
            public Set<Entry<String, Criteria>> entrySet() {
                return constants().entrySet();
            }
        };
    }

    private static Map<String, Criteria> constants() {
        Map<String, Criteria> known = new LinkedHashMap<>();
        for (Field field : Criteria.class.getFields()) {
            try {
                Criteria criteria = (Criteria) field.get(null);
                known.put(criteria.getName(), criteria);
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        return known;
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
