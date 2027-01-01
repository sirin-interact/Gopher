package gopher.live.entity;

import gopher.gen.EntityInfo;
import gopher.gen.Num;
import gopher.gen.OpException;
import gopher.gen.Why;
import gopher.live.Live;
import gopher.live.LiveServer;
import gopher.live.player.HostPlayer;
import gopher.nms.LevelEntities;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/**
 * One object per entity of the core for as long as that lives, because plugins refer to them weakly and find what they know in maps
 * that forget. The core says when an entity whose number we have seen is gone, and never uses the number again.
 */
public final class Entities {
    public static final int NOBODY = -1;
    /** So many numbers belong to each kind of entity. */
    private static final int EACH = 3;

    private final Map<Integer, HostEntity> known = new ConcurrentHashMap<>();
    private volatile double[] sizes;
    /** Entities that players only see when a plugin shows them. */
    private final Set<Integer> unseen = ConcurrentHashMap.newKeySet();

    /** The number of an entity, which a plugin may have implemented itself. */
    public static int idOf(Entity entity) {
        return entity == null ? NOBODY : entity.getEntityId();
    }

    public static int[] idsOf(Collection<? extends Entity> entities) {
        return entities.stream().mapToInt(Entity::getEntityId).toArray();
    }

    public HostEntity known(int id) {
        return known.get(id);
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
        HostEntity earlier = known.putIfAbsent(entity.getEntityId(), entity);
        return earlier == null ? entity : earlier;
    }

    /** The object that plugins hold takes over from one that somebody else has asked for in the meantime. */
    public void replace(HostEntity entity) {
        known.put(entity.getEntityId(), entity);
    }

    /** Whoever holds the entity does not notice that it goes on under another number in another world. */
    public void moved(int id, EntityInfo now) {
        HostEntity entity = known.remove(id);
        if (entity != null) {
            boolean own = entity.moved(now);
            replace(entity); // another thread may have met it there already
            if (!own && entity instanceof HostMob mob) {
                ((LiveServer) Bukkit.getServer()).getMobGoals().moved(mob);
            }
        }
        if (unseen.remove(id)) {
            unseen.add(now.id());
        }
        for (Player player : Live.players().online()) {
            ((HostPlayer) player).renumber(id, now.id());
        }
    }

    /** The usual width, height or height of the eyes of a kind of entity, for those that are gone. */
    double size(int type, Num what) {
        double[] all = sizes;
        if (all == null) {
            sizes = all = Live.core().serverSizes();
        }
        return all[type * EACH + what.ordinal() - Num.WIDTH.ordinal()];
    }

    /** Whoever still holds the entity sees its last state from now on. */
    public void gone(int id, Why why, EntityInfo last, double health, double maxHealth) {
        unseen.remove(id);
        HostEntity entity = known.remove(id);
        if (entity instanceof HostLiving living) {
            living.ended(health, maxHealth);
        }
        boolean destroyed = why == Why.KILLED || why == Why.DISCARDED;
        if (entity != null) {
            entity.gone(last, why);
            Object handle = entity.official();
            if (handle != null) {
                LevelEntities.removed(handle, destroyed);
            }
        }
        if (destroyed) {
            Live.metadata().forget(last.uuid());
        }
        for (Player player : Live.players().online()) {
            ((HostPlayer) player).forget(id);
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
