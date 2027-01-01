package gopher.relink;

import java.util.Set;

/** What the scan of a plugin jar found. Paths are entries of the jar. */
public record LinkReport(
        int classes,
        Set<String> adapted,
        Set<String> broken,
        Set<String> internals,
        boolean formerEnumSets) {
    private static final int SHOWN = 3;

    static final LinkReport EMPTY = new LinkReport(0, Set.of(), Set.of(), Set.of(), false);

    /** Whether everything that the plugin names exists here. */
    public boolean complete() {
        return broken.isEmpty() && internals.isEmpty();
    }

    /** The same for a plugin that is known to do well without server internals. */
    public LinkReport withoutInternals() {
        return new LinkReport(classes, adapted, broken, Set.of(), formerEnumSets);
    }

    /** One line for the log. */
    public String summary() {
        StringBuilder text = new StringBuilder(complete() ? "compatible" : "may miss something");
        if (!adapted.isEmpty()) {
            text.append(", ").append(adapted.size()).append(" of ").append(classes)
                    .append(" classes adapted to this API");
        }
        append(text, broken, "removed API members");
        append(text, internals, "classes of server internals that Gopher does not have");
        return text.toString();
    }

    private static void append(StringBuilder text, Set<String> names, String what) {
        if (names.isEmpty()) {
            return;
        }
        text.append(", uses ").append(names.size()).append(' ').append(what).append(" (");
        text.append(String.join(", ", names.stream().limit(SHOWN).toList()));
        text.append(names.size() > SHOWN ? ", ...)" : ")");
    }
}
