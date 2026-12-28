package gopher.live.entity;

import gopher.gen.EntityInfo;
import gopher.gen.OpException;
import gopher.gen.Why;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/**
 * One object per entity of the core for as long as a plugin holds it. The core says when an entity whose number we have
 * seen is gone, and never uses the number again.
 */
public final class Entities {
    public static final int NOBODY = -1;

    private static final class Handle extends WeakReference<HostEntity> {
        private final int id;

        Handle(HostEntity entity, ReferenceQueue<HostEntity> queue) {
            super(entity, queue);
            id = entity.getEntityId();
        }
    }

    private final Map<Integer, Handle> known = new ConcurrentHashMap<>();
    /** Entities that players only see when a plugin shows them. */
    private final Set<Integer> unseen = ConcurrentHashMap.newKeySet();
    private final ReferenceQueue<HostEntity> collected = new ReferenceQueue<>();

    /** The number of an entity, which a plugin may have implemented itself. */
    public static int idOf(Entity entity) {
        return entity == null ? NOBODY : entity.getEntityId();
    }

    public static int[] idsOf(Collection<? extends Entity> entities) {
        return entities.stream().mapToInt(Entity::getEntityId).toArray();
    }

    public HostEntity known(int id) {
        Handle handle = known.get(id);
        return handle == null ? null : handle.get();
    }

    /** The entity, or null when it is gone or nobody is meant. */
    public Entity byId(int id) {
        if (id < 0) {
            return null;
        }
        HostEntity entity = known(id);
        if (entity != null) {
            return entity;
        }
        try {
            return of(Live.core().entityInfo(id));
        } catch (OpException e) {
            Live.requireGone(e);
            return null;
        }
    }

    /** Null for a player who has just left. */
    public Entity of(EntityInfo info) {
        HostEntity entity = known(info.id());
        if (entity != null) {
            return entity;
        }
        HostEntity fresh = EntityKinds.create(info);
        return fresh == null ? null : enter(fresh);
    }

    public Entity byUuid(UUID uuid) {
        Entity player = Live.players().byUuid(uuid);
        return player != null ? player : byId(Live.core().entityByUuid(uuid));
    }

    public List<Entity> all(int[] ids) {
        List<Entity> entities = new ArrayList<>(ids.length);
        for (int id : ids) {
            Entity entity = byId(id);
            if (entity != null) {
                entities.add(entity);
            }
        }
        return entities;
    }

    /** Another thread may have been faster. Its object wins. */
    public HostEntity enter(HostEntity entity) {
        Handle fresh = new Handle(entity, collected);
        while (true) {
            Handle earlier = known.putIfAbsent(fresh.id, fresh);
            if (earlier == null) {
                return entity;
            }
            HostEntity other = earlier.get();
            if (other != null) {
                return other;
            }
            known.remove(fresh.id, earlier);
        }
    }

    /** The object of a login takes over from one that somebody else has asked for in the meantime. */
    public void replace(HostEntity entity) {
        Handle fresh = new Handle(entity, collected);
        known.put(fresh.id, fresh);
    }

    /** Whoever holds the entity does not notice that it goes on under another number in another world. */
    public void moved(int id, EntityInfo now) {
        Handle handle = known.remove(id);
        HostEntity entity = handle == null ? null : handle.get();
        if (entity != null) {
            entity.moved(now);
            enter(entity);
        }
        if (unseen.remove(id)) {
            unseen.add(now.id());
        }
        for (Player player : Live.players().online()) {
            ((HostPlayer) player).renumber(id, now.id());
        }
    }

    /** Whoever still holds the entity sees its last state from now on. */
    public void gone(int id, Why why, EntityInfo last) {
        unseen.remove(id);
        Handle handle = known.remove(id);
        HostEntity entity = handle == null ? null : handle.get();
        if (entity != null) {
            entity.gone(last, why);
        }
        if (why == Why.KILLED || why == Why.DISCARDED) {
            Live.metadata().forget(last.uuid());
        }
        for (Player player : Live.players().online()) {
            ((HostPlayer) player).forget(id);
        }
    }

    /** Forgets the numbers of entities that no plugin holds any more. */
    public void sweep() {
        for (Object handle = collected.poll(); handle != null; handle = collected.poll()) {
            known.remove(((Handle) handle).id, handle);
        }
    }

    boolean isUnseen(int id) {
        return unseen.contains(id);
    }

    void unseen(HostEntity entity, boolean unseen) {
        int id = entity.getEntityId();
        if (unseen ? this.unseen.add(id) : this.unseen.remove(id)) {
            Live.players().online().forEach(player -> ((HostPlayer) player).unseenByDefault(id, unseen));
        }
    }

    /** Tells the core what somebody who has just come may not see. */
    public void hideUnseenFrom(HostPlayer player) {
        unseen.forEach(id -> player.unseenByDefault(id, true));
    }

    public int count() {
        return known.size();
    }
}
