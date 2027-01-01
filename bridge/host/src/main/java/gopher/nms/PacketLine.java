package gopher.nms;

import gopher.live.schedule.Turn;
import io.netty.channel.EventLoop;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;

/**
 * Keeps the order of what goes to one player while plugins look at some of it on the server thread. A real server sends from that
 * thread, so that later packets cannot overtake. Only the network thread may use it, except where it says something else.
 */
final class PacketLine {
    /** Whoever forgets to go on would stop everything for the player. */
    private static final long LONGEST = 10_000_000_000L;
    /** The place for which the server thread works at the moment. */
    private static final ThreadLocal<Place> CURRENT = new ThreadLocal<>();

    private final PlayerChannel channel;
    private final Deque<Place> places = new ArrayDeque<>();
    private Place filled;

    PacketLine(PlayerChannel channel) {
        this.channel = channel;
    }

    /** What comes instead of a packet that waits for the server thread, and what follows it. */
    final class Place implements Turn {
        private final long begin = System.nanoTime();
        private final List<Runnable> own = new ArrayList<>();
        private final List<Runnable> behind = new ArrayList<>();
        private boolean open = true;

        @Override
        public void take(Runnable work) {
            CURRENT.set(this);
            try {
                work.run();
            } finally {
                CURRENT.remove();
            }
        }

        /** On any thread. The tasks that the work has given to the network thread run before this one. */
        @Override
        public void pass() {
            channel.eventLoop().execute(() -> {
                open = false;
                advance();
            });
        }

        private EventLoop thread() {
            return channel.eventLoop();
        }

        private void fill(Runnable task) {
            channel.flush();
            Place outer = filled;
            filled = this;
            try {
                task.run();
                channel.flush();
            } finally {
                filled = outer;
            }
        }
    }

    /** What work on the server thread gives to the network thread of its place belongs there. On any thread. */
    static Runnable placed(Runnable task, EventLoop thread) {
        Place place = CURRENT.get();
        return place == null || place.thread() != thread ? task : () -> place.fill(task);
    }

    Place reserve() {
        channel.flush();
        Place place = new Place();
        places.add(place);
        return place;
    }

    boolean isEmpty() {
        return places.isEmpty();
    }

    void add(Runnable sending) {
        Place first = places.peek();
        if (first == null || filled == first && first.open) {
            sending.run();
        } else if (filled != null && filled.open) {
            filled.own.add(sending);
        } else {
            places.getLast().behind.add(sending);
            if (System.nanoTime() - first.begin > LONGEST) {
                first.open = false;
                advance();
            }
        }
    }

    private void advance() {
        Place first = places.peek();
        for (; first != null && !first.open; first = places.peek()) {
            places.remove();
            first.own.forEach(Runnable::run);
            first.behind.forEach(Runnable::run);
        }
        if (first != null) {
            first.own.forEach(Runnable::run);
            first.own.clear();
        }
    }

    /** Nobody waits any longer. */
    void release() {
        places.forEach(place -> place.open = false);
        advance();
    }
}
