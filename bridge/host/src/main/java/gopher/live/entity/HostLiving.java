package gopher.live.entity;

import com.destroystokyo.paper.block.TargetBlockInfo;
import com.destroystokyo.paper.entity.TargetEntityInfo;
import gopher.boot.HostContext;
import gopher.gen.AttrState;
import gopher.gen.EffectFlag;
import gopher.gen.EntityInfo;
import gopher.gen.Flag;
import gopher.gen.Num;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.Places;
import gopher.live.world.Rays;
import gopher.nms.Handles;
import gopher.value.attribute.AttributeValues;
import gopher.value.attribute.HostAttribute;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.registry.ElementKinds;
import io.papermc.paper.datacomponent.item.SwingAnimation;
import io.papermc.paper.world.damagesource.CombatTracker;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import org.bukkit.Color;
import org.bukkit.FluidCollisionMode;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Sound;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Projectile;
import org.bukkit.event.entity.ArrowBodyCountChangeEvent;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.entity.EntityRegainHealthEvent.RegainReason;
import org.bukkit.inventory.EntityEquipment;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.BlockIterator;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.Vector;

/** A creature or a player. */
public abstract class HostLiving extends HostEntity implements LivingEntity {
    private static final double MOST_LIFT = 0.4;
    private static final int BYTES_PER_EFFECT = 13;
    private static final String ALONE = "alone";
    private static final String HURT_FROM = "hurtDirection";
    private static final String ICON = "locator_bar_icon";
    private static final Key USUAL_STYLE = Key.key("minecraft", "default");

    private volatile HostEquipment equipment;
    private double lastHealth;
    private double lastMaxHealth;

    // ---- health ----

    /** Whoever leaves with its chunk keeps its health. */
    final void ended(double health, double maxHealth) {
        lastHealth = health;
        lastMaxHealth = maxHealth;
    }

    @Override
    protected double lastNumber(Num what, EntityInfo last) {
        return switch (what) {
            case HEALTH -> lastHealth;
            case MAXHEALTH -> formerMaxHealth();
            default -> super.lastNumber(what, last);
        };
    }

    private double formerMaxHealth() {
        Double usual = lastMaxHealth > 0 ? null : AttributeValues.usual(getType().getKey(), Attribute.MAX_HEALTH);
        return usual == null ? lastMaxHealth : usual;
    }

    @Override
    public double getHealth() {
        return number(Num.HEALTH);
    }

    @Override
    public void setHealth(double health) {
        double most = getMaxHealth();
        if (!(health >= 0 && health <= most) && !isGone()) {
            throw new IllegalArgumentException("a health of " + health + " is not between 0 and " + most);
        }
        number(Num.HEALTH, health);
    }

    @Override
    @SuppressWarnings("deprecation")
    public double getMaxHealth() {
        return number(Num.MAXHEALTH);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setMaxHealth(double health) {
        AttributeInstance most = getAttribute(Attribute.MAX_HEALTH);
        if (health <= 0) {
            throw new IllegalArgumentException("the maximum of health has to be above 0");
        }
        if (most != null) {
            most.setBaseValue(health);
            if (getHealth() > health) {
                setHealth(health);
            }
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void resetMaxHealth() {
        AttributeInstance most = getAttribute(Attribute.MAX_HEALTH);
        if (most != null) {
            setMaxHealth(most.getDefaultValue());
        }
    }

    @Override
    public double getAbsorptionAmount() {
        return number(Num.ABSORPTION);
    }

    @Override
    public void setAbsorptionAmount(double amount) {
        number(Num.ABSORPTION, amount);
    }

    @Override
    public void heal(double amount, RegainReason reason) {
        if (amount > 0) {
            change(core -> core.entityHeal(getEntityId(), amount, reason.name()));
        }
    }

    @Override
    public void kill() {
        setHealth(0);
    }

    @Override
    public void registerAttribute(Attribute attribute) {
        if (getAttribute(attribute) == null) {
            change(core -> core.entitySetAttribute(getEntityId(), Registries.ATTRIBUTES.of(attribute), Double.NaN));
        }
    }

    /** A push away from a place, as a hit gives it. Whoever stands firm feels less of it. */
    @Override
    public void knockback(double strength, double x, double z) {
        AttributeInstance firm = getAttribute(Attribute.KNOCKBACK_RESISTANCE);
        double force = strength * (1 - (firm == null ? 0 : firm.getValue()));
        Vector way = new Vector(x, 0, z);
        if (force <= 0 || way.lengthSquared() == 0) {
            return;
        }
        way.normalize().multiply(force);
        Vector now = getVelocity();
        setVelocity(new Vector(now.getX() / 2 - way.getX(),
                isOnGround() ? Math.min(MOST_LIFT, now.getY() / 2 + force) : now.getY(), now.getZ() / 2 - way.getZ()));
    }

    @Override
    public ItemStack getItemInUse() {
        return hasActiveItem() ? getActiveItem() : null;
    }

    @Override
    public int getItemInUseTicks() {
        return getActiveItemRemainingTime();
    }

    @Override
    public void setItemInUseTicks(int ticks) {
        setActiveItemRemainingTime(ticks);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Block getTargetBlock(int distance, TargetBlockInfo.FluidMode fluids) {
        return getTargetBlockExact(distance, fluids.bukkit);
    }

    @Override
    @SuppressWarnings("deprecation")
    public BlockFace getTargetBlockFace(int distance, TargetBlockInfo.FluidMode fluids) {
        return getTargetBlockFace(distance, fluids.bukkit);
    }

    @Override
    @SuppressWarnings("deprecation")
    public TargetBlockInfo getTargetBlockInfo(int distance, TargetBlockInfo.FluidMode fluids) {
        RayTraceResult hit = rayTraceBlocks(distance, fluids.bukkit);
        return hit == null ? null : new TargetBlockInfo(hit.getHitBlock(), hit.getHitBlockFace());
    }

    @Override
    @SuppressWarnings("deprecation")
    public TargetEntityInfo getTargetEntityInfo(int distance, boolean ignoreBlocks) {
        RayTraceResult hit = rayTraceEntities(distance, ignoreBlocks);
        return hit == null ? null : new TargetEntityInfo(hit.getHitEntity(), hit.getHitPosition());
    }

    @Override
    public boolean isClimbing() {
        String block = getLocation().getBlock().getType().getKey().toString();
        return HostContext.current().pack().tags("block").getOrDefault("minecraft:climbable", Set.of()).contains(block);
    }

    /** What the being would do with its hand. */
    @Override
    public void attack(Entity target) {
        if (getAttribute(Attribute.ATTACK_DAMAGE) == null || !(target instanceof org.bukkit.entity.Damageable)) {
            throw new IllegalArgumentException(getType() + " cannot attack " + target.getType());
        }
        swingMainHand();
        change(core -> core.playerHit(getEntityId(), Entities.idOf(target)));
    }

    @Override
    public Sound getHurtSound() {
        return Voices.of(getType(), "hurt");
    }

    @Override
    public Sound getDeathSound() {
        return Voices.of(getType(), "death");
    }

    @Override
    public void damage(double amount) {
        damage(amount, DamageType.GENERIC, Entities.NOBODY);
    }

    @Override
    public void damage(double amount, Entity source) {
        DamageType type = source instanceof Player ? DamageType.PLAYER_ATTACK
                : source instanceof LivingEntity ? DamageType.MOB_ATTACK : DamageType.GENERIC;
        damage(amount, type, Entities.idOf(source));
    }

    @Override
    public void damage(double amount, DamageSource source) {
        Location from = source.getDamageLocation();
        change(core -> core.entityHurt(getEntityId(), amount, Registries.DAMAGE.of(source.getDamageType()),
                Entities.idOf(source.getCausingEntity()), Entities.idOf(source.getDirectEntity()),
                from == null || from.getWorld() == null ? null : Places.toWire(from)));
    }

    private void damage(double amount, DamageType type, int source) {
        change(core -> core.entityDamage(getEntityId(), amount, Registries.DAMAGE.of(type), source));
    }

    @Override
    public CombatTracker getCombatTracker() {
        return new HostCombatTracker(this);
    }

    @Override
    public Player getKiller() {
        return entity(Num.KILLER) instanceof Player killer ? killer : null;
    }

    @Override
    public void setKiller(Player killer) {
        number(Num.KILLER, Entities.idOf(killer));
    }

    @Override
    public int getNoDamageTicks() {
        return integer(Num.IMMUNEFOR);
    }

    @Override
    public void setNoDamageTicks(int ticks) {
        number(Num.IMMUNEFOR, ticks);
    }

    @Override
    public int getMaximumNoDamageTicks() {
        return integer(Num.MAXIMMUNEFOR);
    }

    @Override
    public void setMaximumNoDamageTicks(int ticks) {
        number(Num.MAXIMMUNEFOR, ticks);
    }

    @Override
    public double getLastDamage() {
        return number(Num.LASTDAMAGE);
    }

    @Override
    public void setLastDamage(double damage) {
        number(Num.LASTDAMAGE, damage);
    }

    @Override
    public int getRemainingAir() {
        return integer(Num.AIR);
    }

    @Override
    public void setRemainingAir(int ticks) {
        number(Num.AIR, ticks);
    }

    @Override
    public int getMaximumAir() {
        return integer(Num.MAXAIR);
    }

    @Override
    public void setMaximumAir(int ticks) {
        number(Num.MAXAIR, ticks);
    }

    private void setAttached(Num what, int value) {
        if (value < 0) {
            throw new IllegalArgumentException(what + " cannot be negative");
        }
        number(what, value);
    }

    @Override
    public int getArrowCooldown() {
        return integer(Num.ARROWCOOLDOWN);
    }

    @Override
    public void setArrowCooldown(int ticks) {
        setAttached(Num.ARROWCOOLDOWN, ticks);
    }

    @Override
    public int getBeeStingerCooldown() {
        return integer(Num.STINGERCOOLDOWN);
    }

    @Override
    public void setBeeStingerCooldown(int ticks) {
        setAttached(Num.STINGERCOOLDOWN, ticks);
    }

    @Override
    public int getNoActionTicks() {
        return integer(ALONE, 0);
    }

    @Override
    public void setNoActionTicks(int ticks) {
        field(ALONE, ticks);
    }

    private float heading(String way) {
        return field("heading") instanceof Compound now ? (float) now.decimal(way, 0) : 0;
    }

    @Override
    public float getForwardsMovement() {
        return heading("ahead");
    }

    @Override
    public float getSidewaysMovement() {
        return heading("left");
    }

    @Override
    public float getUpwardsMovement() {
        return heading("up");
    }

    @Override
    public float getHurtDirection() {
        return (float) decimal(HURT_FROM, 0);
    }

    @Override
    public void setHurtDirection(float direction) {
        field(HURT_FROM, direction);
    }

    @Override
    public int getArrowsInBody() {
        return integer(Num.ARROWS);
    }

    @Override
    public void setArrowsInBody(int count, boolean fireEvent) {
        if (count < 0) {
            throw new IllegalArgumentException("the number of arrows cannot be negative");
        }
        if (fireEvent && ArrowBodyCountChangeEvent.getHandlerList().getRegisteredListeners().length != 0) {
            ArrowBodyCountChangeEvent event = new ArrowBodyCountChangeEvent(this, getArrowsInBody(), count, false);
            if (!event.callEvent()) {
                return;
            }
            count = event.getNewAmount();
        }
        number(Num.ARROWS, count);
    }

    @Override
    public int getBeeStingersInBody() {
        return integer(Num.STINGERS);
    }

    @Override
    public void setBeeStingersInBody(int count) {
        setAttached(Num.STINGERS, count);
    }

    // ---- attributes and effects ----

    @Override
    public AttributeInstance getAttribute(Attribute attribute) {
        int number = Registries.ATTRIBUTES.of(attribute);
        AttrState state = attribute(number);
        if (state == null && official() != null && Handles.knows(official(), attribute)) {
            change(core -> core.entitySetAttribute(getEntityId(), number, Double.NaN));
            state = attribute(number);
        }
        Double usual = AttributeValues.usual(getType().getKey(), attribute);
        if (state == null) {
            return isDead() ? former(attribute, usual) : null;
        }
        HostAttribute instance = AttributeValues.of(attribute, usual == null ? state.base() : usual,
                new AttributeOwner(number, state));
        instance.load(state);
        return instance;
    }

    protected AttrState attribute(int number) {
        Glance seen = glance();
        Optional<AttrState> known = seen == null ? null : seen.attribute(number);
        if (known == null) {
            known = Optional.ofNullable(ask(id -> Live.core().entityAttribute(id, number)));
            if (seen != null) {
                seen.attribute(number, known);
            }
        }
        return known.orElse(null);
    }

    /** Plugins divide the health of who has just died or left by the most that it had. */
    private AttributeInstance former(Attribute attribute, Double usual) {
        Double base = attribute == Attribute.MAX_HEALTH ? Double.valueOf(formerMaxHealth()) : usual;
        if (base == null && official() != null && Handles.knows(official(), attribute)) {
            base = ElementKinds.Attributes.getDefaultValue(attribute); // a plugin has given it to the being
        }
        return base == null ? null : AttributeValues.of(attribute, base, changed -> {});
    }

    private final class AttributeOwner implements HostAttribute.Owner {
        private final int number;
        private AttrState loaded;

        AttributeOwner(int number, AttrState state) {
            this.number = number;
            loaded = state;
        }

        @Override
        public void refresh(HostAttribute instance) {
            if (isGone() || !Live.onServerThread()) {
                return;
            }
            AttrState state = attribute(number);
            if (state != null && state != loaded) {
                instance.load(state);
                loaded = state;
            }
        }

        @Override
        public void baseChanged(HostAttribute instance, double base) {
            loaded = null;
            change(core -> core.entitySetAttribute(getEntityId(), number, base));
        }

        @Override
        public void changed(HostAttribute instance) {
            loaded = null;
            change(core -> core.entitySetModifiers(getEntityId(), number, instance.store().mods()));
        }
    }

    @Override
    public Collection<PotionEffect> getActivePotionEffects() {
        return effects(null);
    }

    /** Only the server thread knows when they can have changed. The others always ask. */
    private byte[] packedEffects() {
        Glance seen = Live.onServerThread() ? glance() : null;
        byte[] packed = seen == null ? null : seen.effects();
        if (packed == null) {
            packed = ask(Live.core()::entityEffects);
            if (seen != null) {
                seen.effects(packed);
            }
        }
        return packed;
    }

    /** The effects of one type, or all of them for null. */
    private List<PotionEffect> effects(PotionEffectType wanted) {
        List<PotionEffect> effects = new ArrayList<>();
        byte[] packed = packedEffects();
        if (packed == null) {
            return effects;
        }
        ByteBuffer in = ByteBuffer.wrap(packed).order(ByteOrder.LITTLE_ENDIAN);
        for (int left = in.getInt(); left > 0 && in.remaining() >= BYTES_PER_EFFECT; left--) {
            PotionEffectType type = Registries.EFFECTS.get(in.getInt());
            int ticks = in.getInt();
            int amplifier = in.getInt();
            int flags = in.get();
            if (type != null && (wanted == null || type.equals(wanted))) {
                effects.add(effect(type, ticks, amplifier, flags));
            }
        }
        return effects;
    }

    public static PotionEffect effect(PotionEffectType type, int ticks, int amplifier, int flags) {
        return new PotionEffect(type, ticks, amplifier, has(flags, EffectFlag.AMBIENT),
                has(flags, EffectFlag.PARTICLES), has(flags, EffectFlag.ICON));
    }

    public static int flagsOf(PotionEffect effect) {
        return (effect.isAmbient() ? 1 << EffectFlag.AMBIENT.ordinal() : 0)
                | (effect.hasParticles() ? 1 << EffectFlag.PARTICLES.ordinal() : 0)
                | (effect.hasIcon() ? 1 << EffectFlag.ICON.ordinal() : 0);
    }

    private static boolean has(int flags, EffectFlag flag) {
        return (flags & 1 << flag.ordinal()) != 0;
    }

    @Override
    public PotionEffect getPotionEffect(PotionEffectType type) {
        List<PotionEffect> found = type == null ? List.of() : effects(type);
        return found.isEmpty() ? null : found.getFirst();
    }

    @Override
    public boolean hasPotionEffect(PotionEffectType type) {
        return getPotionEffect(type) != null;
    }

    @Override
    public boolean addPotionEffect(PotionEffect effect) {
        int flags = flagsOf(effect);
        int type = Registries.EFFECTS.of(effect.getType());
        return Boolean.TRUE.equals(act(id -> Live.core().entityEffectAdd(
                id, type, effect.getDuration(), effect.getAmplifier(), flags)));
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean addPotionEffect(PotionEffect effect, boolean force) {
        return addPotionEffect(effect);
    }

    @Override
    public boolean addPotionEffects(Collection<PotionEffect> effects) {
        boolean all = true;
        for (PotionEffect effect : effects) {
            all &= addPotionEffect(effect);
        }
        return all;
    }

    @Override
    public void removePotionEffect(PotionEffectType type) {
        change(core -> core.entityEffectRemove(getEntityId(), Registries.EFFECTS.of(type)));
    }

    @Override
    public boolean clearActivePotionEffects() {
        Collection<PotionEffect> effects = getActivePotionEffects();
        effects.forEach(effect -> removePotionEffect(effect.getType()));
        return !effects.isEmpty();
    }

    // ---- looking ----

    @Override
    public double getEyeHeight() {
        return number(Num.EYEHEIGHT);
    }

    @Override
    public double getEyeHeight(boolean ignorePose) {
        return getEyeHeight();
    }

    @Override
    public Location getEyeLocation() {
        return getLocation().add(0, getEyeHeight(), 0);
    }

    private List<Block> lookThrough(Set<Material> transparent, int distance, int kept) {
        List<Block> seen = new ArrayList<>();
        BlockIterator way = new BlockIterator(this, Math.clamp(distance, 1, 120));
        while (way.hasNext()) {
            Block block = way.next();
            seen.add(block);
            if (seen.size() > kept) {
                seen.removeFirst();
            }
            Material type = block.getType();
            if (transparent == null ? !type.isAir() : !transparent.contains(type)) {
                break;
            }
        }
        return seen;
    }

    @Override
    public List<Block> getLineOfSight(Set<Material> transparent, int distance) {
        return lookThrough(transparent, distance, Integer.MAX_VALUE);
    }

    @Override
    public Block getTargetBlock(Set<Material> transparent, int distance) {
        return lookThrough(transparent, distance, 1).getFirst();
    }

    @Override
    public List<Block> getLastTwoTargetBlocks(Set<Material> transparent, int distance) {
        return lookThrough(transparent, distance, 2);
    }

    @Override
    public Block getTargetBlockExact(int distance, FluidCollisionMode fluids) {
        RayTraceResult hit = rayTraceBlocks(distance, fluids);
        return hit == null ? null : hit.getHitBlock();
    }

    @Override
    public BlockFace getTargetBlockFace(int distance, FluidCollisionMode fluids) {
        RayTraceResult hit = rayTraceBlocks(distance, fluids);
        return hit == null ? null : hit.getHitBlockFace();
    }

    @Override
    public RayTraceResult rayTraceBlocks(double distance, FluidCollisionMode fluids) {
        Location eyes = getEyeLocation();
        return eyes.getWorld().rayTraceBlocks(eyes, eyes.getDirection(), distance, fluids, false);
    }

    @Override
    public RayTraceResult rayTraceEntities(int distance, boolean ignoreBlocks) {
        Location eyes = getEyeLocation();
        Vector direction = eyes.getDirection();
        RayTraceResult wall = ignoreBlocks ? null : rayTraceBlocks(distance, FluidCollisionMode.NEVER);
        double reach = wall == null ? distance : wall.getHitPosition().distance(eyes.toVector());
        return Rays.nearest(eyes.toVector(), direction, reach, 0, getNearbyEntities(distance, distance, distance));
    }

    @Override
    public Entity getTargetEntity(int distance, boolean ignoreBlocks) {
        RayTraceResult hit = rayTraceEntities(distance, ignoreBlocks);
        return hit == null ? null : hit.getHitEntity();
    }

    @Override
    public boolean hasLineOfSight(Location to) {
        return to.getWorld() == getWorld() && getWorld().lineOfSightExists(getEyeLocation(), to);
    }

    @Override
    public boolean hasLineOfSight(Entity other) {
        return hasLineOfSight(other instanceof LivingEntity living ? living.getEyeLocation() : other.getLocation());
    }

    @Override
    public float getBodyYaw() {
        return (float) number(Num.BODYYAW);
    }

    @Override
    public void setBodyYaw(float yaw) {
        number(Num.BODYYAW, yaw);
    }

    // ---- state ----

    @Override
    public boolean isGliding() {
        return flag(Flag.GLIDING);
    }

    @Override
    public void setGliding(boolean gliding) {
        flag(Flag.GLIDING, gliding);
    }

    @Override
    public boolean isSwimming() {
        return flag(Flag.SWIMMING);
    }

    @Override
    public void setSwimming(boolean swimming) {
        flag(Flag.SWIMMING, swimming);
    }

    @Override
    public boolean isSleeping() {
        return flag(Flag.SLEEPING);
    }

    @Override
    public boolean hasAI() {
        return !flag(Flag.NOAI);
    }

    @Override
    public void setAI(boolean ai) {
        flag(Flag.NOAI, !ai);
    }

    @Override
    public boolean isCollidable() {
        return flag(Flag.COLLIDES);
    }

    @Override
    public void setCollidable(boolean collidable) {
        flag(Flag.COLLIDES, collidable);
    }

    @Override
    public boolean getCanPickupItems() {
        return flag(Flag.PICKSUP);
    }

    @Override
    public void setCanPickupItems(boolean pickup) {
        flag(Flag.PICKSUP, pickup);
    }

    @Override
    public boolean getRemoveWhenFarAway() {
        return !flag("PersistenceRequired", false);
    }

    @Override
    public void setRemoveWhenFarAway(boolean remove) {
        field("PersistenceRequired", Nbt.flag(!remove));
    }

    @Override
    public boolean hasActiveItem() {
        return flag(Flag.USESITEM);
    }

    @Override
    public int getActiveItemUsedTime() {
        return integer(Num.USEDFOR);
    }

    @Override
    public int getActiveItemRemainingTime() {
        return integer(Num.USELEFT);
    }

    @Override
    public void setActiveItemRemainingTime(int ticks) {
        if (ticks < 0) {
            throw new IllegalArgumentException("ticks must be >= 0");
        }
        if (ticks > getActiveItemUsedTime() + getActiveItemRemainingTime()) {
            throw new IllegalArgumentException("ticks must be <= item use duration");
        }
        number(Num.USELEFT, ticks);
    }

    @Override
    public EquipmentSlot getActiveItemHand() {
        return (integer("DATA_LIVING_ENTITY_FLAGS", 0) & 2) != 0 ? EquipmentSlot.OFF_HAND : EquipmentSlot.HAND;
    }

    @Override
    public ItemStack getActiveItem() {
        return hasActiveItem() ? getEquipment().getItem(getActiveItemHand()) : ItemStack.empty();
    }

    @Override
    public void swingMainHand() {
        field("swing", EquipmentSlot.HAND.ordinal());
    }

    @Override
    public void swingOffHand() {
        field("swing", EquipmentSlot.OFF_HAND.ordinal());
    }

    /** Newer versions have it. Clients before 26.3 show the usual swing. */
    public void swingHand(EquipmentSlot hand, SwingAnimation animation) {
        if (hand != EquipmentSlot.HAND && hand != EquipmentSlot.OFF_HAND) {
            throw new IllegalArgumentException("nobody swings with " + hand);
        }
        order("swingAs", Compound.of("off", Nbt.flag(hand == EquipmentSlot.OFF_HAND)).with("kind", animation.type().ordinal()).with("ticks", animation.duration()));
    }

    /** Wears a tool or a piece of armour like its use does. A broken one leaves an empty stack. */
    @Override
    public ItemStack damageItemStack(ItemStack stack, int amount) {
        boolean isCreative = this instanceof HumanEntity human && human.getGameMode() == GameMode.CREATIVE;
        if (stack.isEmpty() || isCreative || !(stack.getItemMeta() instanceof Damageable meta) || meta.isUnbreakable()) {
            return stack;
        }
        int most = meta.hasMaxDamage() ? meta.getMaxDamage() : stack.getType().getMaxDurability();
        if (most <= 0) {
            return stack;
        }
        int resistance = stack.getEnchantmentLevel(Enchantment.UNBREAKING);
        int wear = 0;
        for (int i = 0; i < amount; i++) {
            wear += ThreadLocalRandom.current().nextInt(resistance + 1) == 0 ? 1 : 0;
        }
        if (meta.getDamage() + wear >= most) {
            stack.setAmount(stack.getAmount() - 1);
            return stack.isEmpty() ? ItemStack.empty() : stack;
        }
        meta.setDamage(meta.getDamage() + wear);
        stack.setItemMeta(meta);
        return stack;
    }

    @Override
    public void damageItemStack(EquipmentSlot slot, int amount) {
        EntityEquipment equipment = getEquipment();
        if (equipment != null) {
            equipment.setItem(slot, damageItemStack(equipment.getItem(slot), amount));
        }
    }

    @Override
    public EntityEquipment getEquipment() {
        if (equipment == null) {
            equipment = HostContext.current().synthesizer().<HostEquipment>create(HostEquipment.CLASS).of(this);
        }
        return equipment;
    }

    /** Without a velocity the projectile flies as fast as when the creature shoots it. */
    @Override
    public <T extends Projectile> T launchProjectile(
            Class<? extends T> type, Vector velocity, Consumer<? super T> change) {
        if (isGone()) {
            throw new IllegalStateException(getName() + " is not in a world");
        }
        EntityType kind = Spawner.typeOf(type);
        if (change == null) {
            double speed = velocity == null ? Double.NaN : 0;
            Vector wanted = velocity == null ? new Vector() : velocity;
            return type.cast(Spawner.present(Live.core().entityLaunch(getEntityId(), Registries.ENTITIES.of(kind),
                    wanted.getX() + speed, wanted.getY() + speed, wanted.getZ() + speed), getEyeLocation(), kind,
                    Compound.of("Owner", FieldTable.stored(getUniqueId()))));
        }
        T projectile = type.cast(Spawner.make(getEyeLocation(), kind, Compound.EMPTY));
        projectile.setShooter(this);
        projectile.setVelocity(velocity == null ? getLocation().getDirection() : velocity);
        change.accept(projectile);
        Spawner.add(projectile, SpawnReason.CUSTOM);
        return projectile;
    }

    // ---- the locator bar ----

    private Compound icon() {
        return field(ICON) instanceof Compound icon ? icon : Compound.EMPTY;
    }

    private void icon(String name, Object value) {
        Compound.Builder icon = Compound.builder();
        icon().forEach(icon::put);
        field(ICON, icon.put(name, value).build());
    }

    @Override
    public Key getWaypointStyle() {
        String style = icon().string("style");
        return style == null ? USUAL_STYLE : Key.key(style);
    }

    @Override
    public void setWaypointStyle(Key style) {
        icon("style", (style == null ? USUAL_STYLE : style).asString());
    }

    @Override
    public Color getWaypointColor() {
        return icon().get("color") instanceof Number color ? Color.fromRGB(color.intValue() & 0xFFFFFF) : null;
    }

    @Override
    public void setWaypointColor(Color color) {
        if (color == null) {
            Key style = getWaypointStyle();
            field(ICON, Compound.of("style", style.asString()));
        } else {
            icon("color", color.asRGB());
        }
    }
}
