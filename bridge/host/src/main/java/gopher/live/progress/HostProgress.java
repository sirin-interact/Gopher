package gopher.live.progress;

import gopher.boot.HostContext;
import gopher.gen.AdvancementState;
import gopher.live.Live;
import gopher.live.player.HostHuman;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Date;
import java.util.List;
import org.bukkit.advancement.Advancement;
import org.bukkit.advancement.AdvancementProgress;

/** What a player has done for an advancement. The core knows it, so this never gets old. */
public abstract class HostProgress implements AdvancementProgress {
    static final String CLASS = "org.bukkit.craftbukkit.advancement.CraftAdvancementProgress";
    private static final long NEVER = 0;

    private HostHuman player;
    private HostAdvancement advancement;

    public static AdvancementProgress of(HostHuman player, Advancement advancement) {
        if (!(advancement instanceof HostAdvancement known)) {
            throw new IllegalArgumentException(advancement + " is no advancement of this server");
        }
        HostProgress progress = HostContext.current().synthesizer().create(CLASS);
        progress.player = player;
        progress.advancement = known;
        return progress;
    }

    private AdvancementState state() {
        return player.ask(id -> Live.core().playerProgress(id, advancement.name()));
    }

    @Override
    public Advancement getAdvancement() {
        return advancement;
    }

    @Override
    public boolean isDone() {
        AdvancementState now = state();
        return now != null && now.done();
    }

    private boolean change(String criterion, boolean on) {
        return Boolean.TRUE.equals(player.ask(id -> Live.core().playerAward(id, advancement.name(), criterion, on)));
    }

    @Override
    public boolean awardCriteria(String criterion) {
        return change(criterion, true);
    }

    @Override
    public boolean revokeCriteria(String criterion) {
        return change(criterion, false);
    }

    @Override
    public Date getDateAwarded(String criterion) {
        int at = advancement.criteria().indexOf(criterion);
        AdvancementState now = at < 0 ? null : state();
        return now == null || now.at().get(at) == NEVER ? null : new Date(now.at().get(at));
    }

    private Collection<String> criteria(boolean met) {
        List<String> found = new ArrayList<>();
        AdvancementState now = state();
        List<String> all = advancement.criteria();
        for (int i = 0; i < all.size(); i++) {
            if (met == (now != null && now.at().get(i) != NEVER)) {
                found.add(all.get(i));
            }
        }
        return Collections.unmodifiableList(found);
    }

    @Override
    public Collection<String> getRemainingCriteria() {
        return criteria(false);
    }

    @Override
    public Collection<String> getAwardedCriteria() {
        return criteria(true);
    }
}
