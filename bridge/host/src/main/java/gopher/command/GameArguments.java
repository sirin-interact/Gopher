package gopher.command;

import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.suggestion.Suggestions;
import com.mojang.brigadier.suggestion.SuggestionsBuilder;
import io.papermc.paper.command.brigadier.argument.CustomArgumentType;
import io.papermc.paper.registry.RegistryKey;
import java.util.Collection;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import org.bukkit.NamespacedKey;

/** Argument types for plugins that look for the classes of the game. Their constructors take what those of the game take. */
public final class GameArguments {
    private static final VanillaArguments TYPES = new VanillaArguments();
    private static final Map<String, Class<? extends ArgumentType<?>>> CLASSES = Map.ofEntries(
            Map.entry("entity", Selector.class), Map.entry("vec3", Place.class), Map.entry("vec2", Column.class),
            Map.entry("block_pos", BlockPlace.class), Map.entry("dimension", Dimension.class),
            Map.entry("resource_location", Id.class), Map.entry("uuid", Uuid.class), Map.entry("message", Message.class),
            Map.entry("item_stack", Stack.class), Map.entry("item_predicate", StackFilter.class),
            Map.entry("block_predicate", BlockFilter.class), Map.entry("item_enchantment", Enchantment.class));

    private GameArguments() {}

    public static Class<? extends ArgumentType<?>> byKey(NamespacedKey key) {
        Class<? extends ArgumentType<?>> type = CLASSES.get(key.getKey());
        if (type == null) {
            throw new IllegalArgumentException("Gopher has no class for the argument type " + key);
        }
        return type;
    }

    /** Leaves everything to a type that clients know. */
    public abstract static class Borrowed implements CustomArgumentType<Object, Object> {
        private final ArgumentType<Object> type;

        @SuppressWarnings("unchecked")
        Borrowed(ArgumentType<?> type) {
            this.type = (ArgumentType<Object>) type;
        }

        @Override
        public final ArgumentType<Object> getNativeType() {
            return type;
        }

        @Override
        public final Object parse(StringReader reader) throws CommandSyntaxException {
            return type.parse(reader);
        }

        @Override
        public final <S> CompletableFuture<Suggestions> listSuggestions(CommandContext<S> context, SuggestionsBuilder builder) {
            return type.listSuggestions(context, builder);
        }

        @Override
        public final Collection<String> getExamples() {
            return type.getExamples();
        }
    }

    public static final class Selector extends Borrowed {
        public Selector(boolean single, boolean playersOnly) {
            super(playersOnly ? single ? TYPES.player() : TYPES.players() : single ? TYPES.entity() : TYPES.entities());
        }
    }

    public static final class Place extends Borrowed {
        public Place(boolean centreIntegers) {
            super(TYPES.finePosition(centreIntegers));
        }
    }

    public static final class Column extends Borrowed {
        public Column(boolean centreIntegers) {
            super(TYPES.columnFinePosition(centreIntegers));
        }
    }

    public static final class BlockPlace extends Borrowed {
        public BlockPlace() {
            super(TYPES.blockPosition());
        }
    }

    public static final class Dimension extends Borrowed {
        public Dimension() {
            super(TYPES.world());
        }
    }

    public static final class Message extends Borrowed {
        public Message() {
            super(TYPES.signedMessage());
        }
    }

    public static final class Id extends Borrowed {
        public Id() {
            super(TYPES.namespacedKey());
        }
    }

    public static final class Uuid extends Borrowed {
        public Uuid() {
            super(TYPES.uuid());
        }
    }

    public static final class Stack extends Borrowed {
        public Stack() {
            super(TYPES.itemStack());
        }
    }

    public static final class StackFilter extends Borrowed {
        public StackFilter() {
            super(TYPES.itemStackPredicate());
        }
    }

    public static final class BlockFilter extends Borrowed {
        public BlockFilter() {
            super(TYPES.blockInWorldPredicate());
        }
    }

    public static final class Enchantment extends Borrowed {
        public Enchantment() {
            super(TYPES.resource(RegistryKey.ENCHANTMENT));
        }
    }
}
