package gopher.live.player;

import gopher.live.Live;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;
import org.bukkit.entity.Player;

/** Reads each group of online players once when a plugin goes through the list. Server thread only. */
final class PlayerReads<T> {
    private static final int LIMIT = 128;
    private static final int NONE = -1;

    private static final class Group<T> {
        final int[] ids;
        long when;
        List<T> answers;

        Group(int count) {
            ids = new int[count];
        }
    }

    private final Function<int[], List<T>> read;
    private List<Group<T>> groups;
    private long moment;
    private int first;
    private int second;

    PlayerReads(Function<int[], List<T>> read) {
        this.read = read;
    }

    void changed() {
        groups = null;
        moment = 0;
    }

    private void arrange(List<Player> order) {
        groups = new ArrayList<>((order.size() + LIMIT - 1) / LIMIT);
        int index = 0;
        for (Player member : order) {
            HostPlayer player = (HostPlayer) member;
            if (index % LIMIT == 0) {
                groups.add(new Group<>(Math.min(order.size() - index, LIMIT)));
            }
            player.readIndex = index;
            groups.get(index / LIMIT).ids[index % LIMIT] = player.getEntityId();
            index++;
        }
    }

    T of(HostPlayer player, List<Player> order) {
        if (order.size() < 3) {
            return null;
        }
        long now = Live.core().moment();
        if (now == 0 || player.listedBy != Live.players() || !player.isInWorld()) {
            return null;
        }
        // Looking at one player, or a pair in an event, should not fetch all the others.
        int id = player.getEntityId();
        if (moment != now) {
            moment = now;
            first = id;
            second = NONE;
            return null;
        }
        if (first != NONE) {
            if (id == first || id == second) {
                return null;
            }
            if (second == NONE) {
                second = id;
                return null;
            }
            first = NONE;
        }
        if (groups == null) {
            arrange(order);
        }
        int index = player.readIndex;
        Group<T> group = groups.get(index / LIMIT);
        int slot = index % LIMIT;
        if (group.ids[slot] != id) {
            changed();
            return null;
        }
        if (group.when != now) {
            List<T> rows = read.apply(group.ids);
            if (now != Live.core().moment() || now != moment || rows.size() != group.ids.length) {
                return null;
            }
            group.answers = rows;
            group.when = now;
        }
        return group.answers.get(slot);
    }
}
