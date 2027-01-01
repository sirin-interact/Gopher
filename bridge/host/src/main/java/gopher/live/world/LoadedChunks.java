package gopher.live.world;

import gopher.gen.OpException;
import gopher.link.SharedWorlds;
import gopher.live.Live;
import java.util.concurrent.atomic.AtomicReferenceArray;

/**
 * What the core has said about chunks being loaded. An answer counts as long as the shared counter of the chunk stands
 * still, which the core changes whenever the chunk comes or goes. Plugins that look at the packets of chunks ask about the
 * neighbours of every one of them, on the thread on which the packets of all players wait meanwhile.
 */
final class LoadedChunks {
    /** The section whose counter the core also changes when its chunk comes or goes. */
    private static final int SECTION = 15;
    /** A power of two, for the chunks that all players see together. */
    private static final int ANSWERS = 1 << 17;
    /** All threads share them, so each answer is one object that never changes. */
    private static final AtomicReferenceArray<Answer> KNOWN = new AtomicReferenceArray<>(ANSWERS);

    private record Answer(int world, int x, int z, int revision, boolean loaded) {
        boolean isFor(int world, int x, int z) {
            return this.x == x && this.z == z && this.world == world;
        }
    }

    private LoadedChunks() {}

    static boolean has(int world, int x, int z) {
        SharedWorlds worlds = Live.region().worlds();
        if (worlds != null && worlds.has(world, x, z)) {
            return true;
        }
        int first = (x * 0x9E3779B1 ^ z * 0x85EBCA6B ^ world * 0xC2B2AE35) >>> 15;
        int second = first ^ 1;
        // The counter is read first: what changes meanwhile makes the answer old, never wrongly new.
        int revision = Live.region().sectionRevision(world, x, SECTION, z);
        Answer one = KNOWN.get(first);
        if (one != null && one.revision == revision && one.isFor(world, x, z)) {
            return one.loaded;
        }
        Answer other = KNOWN.get(second);
        if (other != null && other.revision == revision && other.isFor(world, x, z)) {
            return other.loaded;
        }
        boolean loaded;
        try {
            loaded = Live.core().worldLoaded(world, x, z);
        } catch (OpException e) {
            Live.requireGone(e);
            return false; // the world is closed
        }
        // Its own old answer goes first, then a free place, then the neighbour that somebody else may still need.
        boolean here = one == null || one.isFor(world, x, z) || other != null && !other.isFor(world, x, z);
        KNOWN.set(here ? first : second, new Answer(world, x, z, revision, loaded));
        return loaded;
    }
}
