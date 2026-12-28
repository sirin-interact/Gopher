package gopher.nms;

import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.type;

import java.lang.ScopedValue.CallableOp;
import java.util.function.Supplier;
import org.bukkit.command.CommandSender;

/** Tells the argument types of the game for whom they parse. Older versions do not ask. */
final class ParseScope {
    private static final boolean EXISTS = Official.exists("commands.CommandBox");

    private ParseScope() {}

    @SuppressWarnings("unchecked")
    static <T> T run(CommandSender sender, Supplier<T> action) {
        if (!EXISTS) {
            return action.get();
        }
        Object context = callStatic(type("commands.ParseContext"), "of", Handles.commandSource(sender));
        CallableOp<T, RuntimeException> body = action::get;
        return (T) callStatic(type("commands.CommandBox"), "runWithParseContext", body, context);
    }
}
