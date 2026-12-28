package gopher.live.world;

import gopher.live.Live;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.WeakReference;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/**
 * What plugins keep with the chunks of a world. All callers share one container per chunk for as long as somebody holds
 * it, so that none of them overwrites what another one has added.
 */
final class ChunkData {
    private static final class Handle extends WeakReference<DataContainer> {
        private final long chunk;

        Handle(long chunk, DataContainer container, ReferenceQueue<DataContainer> queue) {
            super(container, queue);
            this.chunk = chunk;
        }
    }

    private final HostWorld world;
    private final Map<Long, Handle> known = new ConcurrentHashMap<>();
    private final ReferenceQueue<DataContainer> collected = new ReferenceQueue<>();

    ChunkData(HostWorld world) {
        this.world = world;
    }

    DataContainer of(int x, int z) {
        long chunk = HostWorld.pack(x, z);
        while (true) {
            Handle handle = known.get(chunk);
            DataContainer container = handle == null ? null : handle.get();
            if (container != null) {
                return container;
            }
            sweep();
            if (handle != null) {
                known.remove(chunk, handle);
            }
            container = read(x, z);
            if (known.putIfAbsent(chunk, new Handle(chunk, container, collected)) == null) {
                return container;
            }
        }
    }

    private DataContainer read(int x, int z) {
        Compound stored = (Compound) NbtReader.network(Live.core().worldChunkData(world.id(), x, z));
        return DataContainer.of(stored).onChange(changed ->
                Live.core().worldSetChunkData(world.id(), x, z, NbtWriter.network(changed)));
    }

    private void sweep() {
        for (Object gone = collected.poll(); gone != null; gone = collected.poll()) {
            known.remove(((Handle) gone).chunk, gone);
        }
    }

    int count() {
        return known.size();
    }
}
