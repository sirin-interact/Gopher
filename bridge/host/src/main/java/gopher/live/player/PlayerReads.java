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
    private int prefix;
    private int repeatAt;

    PlayerReads(Function<int[], List<T>> read) {
        this.read = read;
    }

    void changed() {
        groups = null;
        moment = 0;
        prefix = 0;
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
        int count = order.size();
        if (count < 3) {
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
            // After a full traversal in roster order, allow a new batch from the first player
            // on the very next tick. Only the access pattern survives, never the answers.
            boolean repeat = prefix == count && Live.tick() == repeatAt && player == order.getFirst();
            prefix = 0;
            first = repeat ? NONE : id;
            second = NONE;
            if (!repeat) {
                return null;
            }
        }
        if (first != NONE) {
            if (id == first || id == second) {
                return null;
            }
            if (second == NONE) {
                second = id;
                return null;
            }
            if (first == order.getFirst().getEntityId() && second == order.get(1).getEntityId()) {
                prefix = 2;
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
        if (index == prefix) {
            prefix++;
            if (prefix == count) {
                repeatAt = Live.tick() + 1;
            }
        }
        return group.answers.get(slot);
    }
}
