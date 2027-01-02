package gopher.live.entity;

import gopher.gen.EntityInfo;
import gopher.gen.Loc;
import gopher.value.nbt.Nbt;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.bukkit.damage.DamageSource;
import org.bukkit.entity.ComplexEntityPart;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.EnderDragonPart;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.util.BoundingBox;

/** A dragon and its parts, which players hit in its place. */
public abstract class HostDragon extends HostMob implements EnderDragon {
    private static final int PARTS = 8;

    private Set<ComplexEntityPart> parts;

    @Override
    public synchronized Set<ComplexEntityPart> getParts() {
        if (parts == null) {
            Set<ComplexEntityPart> all = new LinkedHashSet<>();
            for (int i = 0; i < PARTS; i++) {
                Part part = EntityKinds.dragonPart();
                part.of(this, i);
                all.add(part);
            }
            parts = Collections.unmodifiableSet(all);
        }
        return parts;
    }

    /** One of them. It does nothing by itself. */
    public abstract static class Part extends HostEntity implements EnderDragonPart {
        private static final int CORNERS = 6;
        private static final int NO_TYPE = -1;

        private HostDragon dragon;
        private int number;

        private void of(HostDragon dragon, int number) {
            this.dragon = dragon;
            this.number = number;
            UUID own = UUID.nameUUIDFromBytes((dragon.getUniqueId() + "/" + number).getBytes(StandardCharsets.UTF_8));
            sketch(dragon.getEntityId() + 1 + number, own, EntityType.UNKNOWN, () -> {
                EntityInfo whole = dragon.info();
                BoundingBox box = getBoundingBox();
                Loc at = new Loc(whole.at().w(), box.getCenterX(), box.getMinY(), box.getCenterZ(), whole.at().yaw(), whole.at().pitch());
                return new EntityInfo(getEntityId(), own, NO_TYPE, at, whole.vel(), whole.flags(), null);
            });
        }

        @Override
        public EnderDragon getParent() {
            return dragon;
        }

        @Override
        public BoundingBox getBoundingBox() {
            List<Object> all = Nbt.list(dragon.field("limbs"));
            if (all.size() < (number + 1) * CORNERS) {
                return dragon.getBoundingBox();
            }
            double[] at = all.subList(number * CORNERS, (number + 1) * CORNERS).stream().mapToDouble(value -> ((Number) value).doubleValue()).toArray();
            return new BoundingBox(at[0], at[1], at[2], at[3], at[4], at[5]);
        }

        @Override
        public double getWidth() {
            return getBoundingBox().getWidthX();
        }

        @Override
        public double getHeight() {
            return getBoundingBox().getHeight();
        }

        @Override
        public boolean isDead() {
            return dragon.isDead();
        }

        @Override
        public void damage(double amount) {
            dragon.damage(amount);
        }

        @Override
        public void damage(double amount, Entity source) {
            dragon.damage(amount, source);
        }

        @Override
        public void damage(double amount, DamageSource source) {
            dragon.damage(amount, source);
        }

        @Override
        public double getHealth() {
            return dragon.getHealth();
        }

        @Override
        public void setHealth(double health) {
            dragon.setHealth(health);
        }

        @Override
        public double getMaxHealth() {
            return dragon.getMaxHealth();
        }
    }
}
