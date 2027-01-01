package gopher.live.entity;

import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.Collection;
import java.util.List;
import java.util.UUID;
import java.util.function.Function;
import org.bukkit.Color;
import org.bukkit.Material;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.FireworkMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;
import org.bukkit.projectiles.ProjectileSource;
import org.bukkit.util.Vector;

/** What flies, and who sent it. */
public final class ProjectileTraits {
    private static final String GOES_OFF = "goOff";

    private ProjectileTraits() {}

    public static ProjectileSource getShooter(HostEntity self) {
        Integer shooter = self.ask(Live.core()::entityShooter);
        return shooter != null && Live.entities().byId(shooter) instanceof ProjectileSource source ? source : null;
    }

    public static void setShooter(HostEntity self, ProjectileSource shooter) {
        self.field("Owner", FieldTable.stored(shooter instanceof Entity entity ? entity.getUniqueId() : null));
    }

    public static UUID getOwnerUniqueId(HostEntity self) {
        return FieldTable.uuid(self.field("Owner"));
    }

    public static void hitEntity(HostEntity self, Entity entity) {
        self.order("hit", entity.getEntityId());
    }

    /** The core does not care where on its body something is hit. */
    public static void hitEntity(HostEntity self, Entity entity, Vector from) {
        hitEntity(self, entity);
    }

    /** For the API nobody hits what a plugin hides from him. */
    public static boolean canHitEntity(HostEntity self, Entity entity) {
        return !(getShooter(self) instanceof Player shooter && !shooter.canSee(entity)) && self.did("canHit", entity.getEntityId());
    }

    private static HostStack item(HostEntity self, String field, Material usual) {
        Compound stored = (Compound) self.field(field);
        return stored.isEmpty() ? Stacks.of(usual, 1) : Stacks.fromForeign(stored);
    }

    public static final class OfFirework {
        private static final String ITEM = "DATA_ID_FIREWORKS_ITEM";

        private OfFirework() {}

        public static ItemStack getItem(HostEntity self) {
            return item(self, ITEM, Material.FIREWORK_ROCKET);
        }

        public static void setItem(HostEntity self, ItemStack item) {
            self.field(ITEM, FieldTable.stored(item == null ? Stacks.of(Material.FIREWORK_ROCKET, 1) : item));
        }

        public static FireworkMeta getFireworkMeta(HostEntity self) {
            return (FireworkMeta) getItem(self).getItemMeta();
        }

        public static void setFireworkMeta(HostEntity self, FireworkMeta meta) {
            HostStack item = item(self, ITEM, Material.FIREWORK_ROCKET);
            item.setItemMeta(meta);
            setItem(self, item);
        }

        private static final String ATTACHED = "DATA_ATTACHED_TO_TARGET";

        public static LivingEntity getAttachedTo(HostEntity self) {
            return self.field(ATTACHED) instanceof Number id && Live.entities().byId(id.intValue()) instanceof LivingEntity entity
                    ? entity : null;
        }

        public static boolean setAttachedTo(HostEntity self, LivingEntity entity) {
            self.field(ATTACHED, entity == null ? Compound.EMPTY : Entities.idOf(entity));
            return true;
        }

        public static LivingEntity getBoostedEntity(HostEntity self) {
            return getAttachedTo(self);
        }

        public static void detonate(HostEntity self) {
            self.field("LifeTime", 0);
        }

        public static UUID getSpawningEntity(HostEntity self) {
            return getOwnerUniqueId(self);
        }
    }

    /** Fireballs gain speed in the direction in which they fly. */
    public static final class OfFireball {
        private static final String GAIN = "acceleration_power";

        private OfFireball() {}

        private static double gain(HostEntity self) {
            return self.decimal(GAIN, 0);
        }

        public static Vector getAcceleration(HostEntity self) {
            Vector way = self.getVelocity();
            return way.isZero() ? way : way.normalize().multiply(gain(self));
        }

        public static void setAcceleration(HostEntity self, Vector acceleration) {
            self.field(GAIN, acceleration.length());
            self.setVelocity(acceleration);
        }

        public static Vector getDirection(HostEntity self) {
            return getAcceleration(self);
        }

        public static void setDirection(HostEntity self, Vector direction) {
            if (direction.isZero()) {
                setAcceleration(self, direction);
                return;
            }
            double speed = self.getVelocity().length();
            self.setVelocity(direction.clone().normalize().multiply(speed > 0 ? speed : gain(self)));
        }

        public static void setPower(HostEntity self, Vector power) {
            setAcceleration(self, power);
        }

        public static Vector getPower(HostEntity self) {
            return getAcceleration(self);
        }
    }

    public static final class OfPotion {
        private static final String ITEM = "DATA_ITEM_STACK";

        private OfPotion() {}

        public static PotionMeta getPotionMeta(HostEntity self) {
            return (PotionMeta) item(self, ITEM, Material.SPLASH_POTION).getItemMeta();
        }

        public static void setPotionMeta(HostEntity self, PotionMeta meta) {
            HostStack item = item(self, ITEM, Material.SPLASH_POTION);
            item.setItemMeta(meta);
            self.field(ITEM, FieldTable.stored(item));
        }

        public static Collection<PotionEffect> getEffects(HostEntity self) {
            return getPotionMeta(self).getAllEffects();
        }

        public static void splash(HostEntity self) {
            self.order(GOES_OFF, Compound.EMPTY);
        }
    }

    public static final class OfWindCharge {
        private OfWindCharge() {}

        public static void explode(HostEntity self) {
            self.order(GOES_OFF, Compound.EMPTY);
        }
    }

    /** Tipped arrows carry the potion in the item they turn into. */
    private static <T> T potion(HostEntity self, String field, Material usual, Function<PotionMeta, T> action, boolean save) {
        HostStack found = item(self, field, usual);
        HostStack item = found.getItemMeta() instanceof PotionMeta ? found : Stacks.of(usual, 1);
        PotionMeta meta = (PotionMeta) item.getItemMeta();
        T result = action.apply(meta);
        if (save) {
            item.setItemMeta(meta);
            self.field(field, FieldTable.stored(item));
        }
        return result;
    }

    public static final class OfArrow {
        private OfArrow() {}

        private static <T> T read(HostEntity self, Function<PotionMeta, T> action) {
            return potion(self, "item", Material.TIPPED_ARROW, action, false);
        }

        private static <T> T change(HostEntity self, Function<PotionMeta, T> action) {
            return potion(self, "item", Material.TIPPED_ARROW, action, true);
        }

        public static PotionType getBasePotionType(HostEntity self) {
            return read(self, PotionMeta::getBasePotionType);
        }

        public static void setBasePotionType(HostEntity self, PotionType type) {
            change(self, meta -> {
                meta.setBasePotionType(type);
                return null;
            });
        }

        public static Color getColor(HostEntity self) {
            return read(self, PotionMeta::getColor);
        }

        public static void setColor(HostEntity self, Color color) {
            change(self, meta -> {
                meta.setColor(color);
                return null;
            });
        }

        public static boolean hasCustomEffects(HostEntity self) {
            return read(self, PotionMeta::hasCustomEffects);
        }

        public static List<PotionEffect> getCustomEffects(HostEntity self) {
            return read(self, PotionMeta::getCustomEffects);
        }

        public static boolean addCustomEffect(HostEntity self, PotionEffect effect, boolean overwrite) {
            return change(self, meta -> meta.addCustomEffect(effect, overwrite));
        }

        public static boolean removeCustomEffect(HostEntity self, PotionEffectType type) {
            return change(self, meta -> meta.removeCustomEffect(type));
        }

        public static boolean hasCustomEffect(HostEntity self, PotionEffectType type) {
            return read(self, meta -> meta.hasCustomEffect(type));
        }

        public static void clearCustomEffects(HostEntity self) {
            change(self, PotionMeta::clearCustomEffects);
        }
    }

    /** A cloud saves its potion like an item does, under its own key. */
    public static final class OfCloud {
        private static final String CONTENTS = "potion_contents";
        private static final String COMPONENT = "minecraft:potion_contents";

        private OfCloud() {}

        private static HostStack bottle(HostEntity self) {
            HostStack bottle = Stacks.of(Material.LINGERING_POTION, 1);
            Compound contents = (Compound) self.field(CONTENTS);
            if (!contents.isEmpty()) {
                bottle.component(COMPONENT, contents);
            }
            return bottle;
        }

        private static <T> T change(HostEntity self, Function<PotionMeta, T> action) {
            HostStack bottle = bottle(self);
            PotionMeta meta = (PotionMeta) bottle.getItemMeta();
            T result = action.apply(meta);
            bottle.setItemMeta(meta);
            Object contents = bottle.component(COMPONENT);
            self.field(CONTENTS, contents == null ? Compound.EMPTY : contents);
            return result;
        }

        private static PotionMeta meta(HostEntity self) {
            return (PotionMeta) bottle(self).getItemMeta();
        }

        public static PotionType getBasePotionType(HostEntity self) {
            return meta(self).getBasePotionType();
        }

        public static void setBasePotionType(HostEntity self, PotionType type) {
            change(self, meta -> {
                meta.setBasePotionType(type);
                return null;
            });
        }

        public static Color getColor(HostEntity self) {
            return meta(self).getColor();
        }

        public static void setColor(HostEntity self, Color color) {
            change(self, meta -> {
                meta.setColor(color);
                return null;
            });
        }

        public static boolean hasCustomEffects(HostEntity self) {
            return meta(self).hasCustomEffects();
        }

        public static List<PotionEffect> getCustomEffects(HostEntity self) {
            return meta(self).getCustomEffects();
        }

        public static boolean addCustomEffect(HostEntity self, PotionEffect effect, boolean overwrite) {
            return change(self, meta -> meta.addCustomEffect(effect, overwrite));
        }

        public static boolean removeCustomEffect(HostEntity self, PotionEffectType type) {
            return change(self, meta -> meta.removeCustomEffect(type));
        }

        public static boolean hasCustomEffect(HostEntity self, PotionEffectType type) {
            return meta(self).hasCustomEffect(type);
        }

        public static void clearCustomEffects(HostEntity self) {
            change(self, PotionMeta::clearCustomEffects);
        }

        public static ProjectileSource getSource(HostEntity self) {
            UUID owner = getOwnerUniqueId(self);
            return owner != null && Live.entities().byUuid(owner) instanceof ProjectileSource source ? source : null;
        }

        public static void setSource(HostEntity self, ProjectileSource source) {
            setShooter(self, source);
        }

        public static UUID getOwnerUniqueId(HostEntity self) {
            return FieldTable.uuid(self.field("Owner"));
        }
    }
}
