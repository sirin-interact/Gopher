package gopher.live.board;

import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.lang.ref.PhantomReference;
import java.lang.ref.Reference;
import java.lang.ref.ReferenceQueue;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.entity.Entity;
import org.bukkit.scoreboard.ScoreboardManager;

/** The scoreboards of the core. Plugins hold those that they have made, and players those that they see. */
public final class Boards {
    static final int MAIN = 0;

    private final ReferenceQueue<HostScoreboard> collected = new ReferenceQueue<>();
    private final Set<Handle> known = ConcurrentHashMap.newKeySet();
    private HostScoreboard main;

    private static final class Handle extends PhantomReference<HostScoreboard> {
        private final int id;

        Handle(HostScoreboard board, ReferenceQueue<HostScoreboard> queue) {
            super(board, queue);
            id = board.id();
        }
    }

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(Manager.CLASS).extending(Manager.class.getName()));
        synthesizer.register(ClassSpec.named(HostScoreboard.CLASS).extending(HostScoreboard.class.getName()));
        synthesizer.register(ClassSpec.named(HostObjective.CLASS).extending(HostObjective.class.getName()));
        synthesizer.register(ClassSpec.named(HostScore.CLASS).extending(HostScore.class.getName()));
        synthesizer.register(ClassSpec.named(HostTeam.CLASS).extending(HostTeam.class.getName()));
        synthesizer.register(ClassSpec.named(HostCriteria.CLASS).extending(HostCriteria.class.getName())
                .constant("DEFAULTS", Map.class.getName(), HostCriteria.class.getName(), "known"));
    }

    /** What the server hands out. */
    public abstract static class Manager implements ScoreboardManager {
        static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftScoreboardManager";

        @Override
        public HostScoreboard getMainScoreboard() {
            return Live.boards().main();
        }

        @Override
        public HostScoreboard getNewScoreboard() {
            return Live.boards().create();
        }
    }

    public static ScoreboardManager manager() {
        return HostContext.current().synthesizer().create(Manager.CLASS);
    }

    public synchronized HostScoreboard main() {
        if (main == null) {
            main = HostScoreboard.of(MAIN);
        }
        return main;
    }

    private HostScoreboard create() {
        HostScoreboard board = HostScoreboard.of(Live.core().boardCreate());
        known.add(new Handle(board, collected));
        return board;
    }

    /** Gives boards back that nobody holds any more. */
    public void sweep() {
        for (Reference<?> gone = collected.poll(); gone != null; gone = collected.poll()) {
            Handle handle = (Handle) gone;
            known.remove(handle);
            Live.core().boardFree(handle.id);
        }
    }

    /** The name that an entity has on boards. */
    static String entryOf(Entity entity) {
        return entity.getScoreboardEntryName();
    }
}
