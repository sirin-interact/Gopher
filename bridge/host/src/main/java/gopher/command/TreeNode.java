package gopher.command;

import java.util.List;

/**
 * One node of the command tree a player may see. Parser names are those of the newest version. The parser option is the
 * flag byte of entity, vec2 and vec3, the registry of resource, or the regular expression of pattern.
 */
public record TreeNode(
        int kind,
        String name,
        int flags,
        List<Integer> children,
        int redirect,
        String parser,
        Double minimum,
        Double maximum,
        String option,
        List<String> literals) {
    public static final int ROOT = 0;
    public static final int LITERAL = 1;
    public static final int ARGUMENT = 2;
    public static final int EXECUTABLE = 4;
    public static final int ASKS_SERVER = 16;
    public static final int RESTRICTED = 32;
    public static final int NO_REDIRECT = -1;
}
