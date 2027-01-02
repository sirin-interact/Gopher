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
    /** Marks a command that plugins do not want to be shown, or, at the root, that they are not done yet and have to be asked again. */
    public static final int HIDDEN = 64;
    /** Marks a command whose arguments are those that plugins have given it, also when it is one of the core. */
    public static final int AS_IT_IS = 128;
    /** Marks a command of the core with arguments that plugins want to have beside those that only the core knows. */
    public static final int ON_TOP = HIDDEN | AS_IT_IS;
    public static final List<TreeNode> LATER = List.of(new TreeNode(ROOT, "", HIDDEN, List.of(), NO_REDIRECT, "", null, null, "", List.of()));

    TreeNode with(int mark) {
        return new TreeNode(kind, name, flags | mark, children, redirect, parser, minimum, maximum, option, literals);
    }
}
