package gopher.live.entity;

import gopher.gen.Fight;
import gopher.gen.Loc;
import gopher.gen.Pain;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.Places;
import gopher.value.damage.DamageSources;
import gopher.value.damage.HostCombatEntry;
import io.papermc.paper.world.damagesource.CombatEntry;
import io.papermc.paper.world.damagesource.CombatTracker;
import io.papermc.paper.world.damagesource.FallLocationType;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;

/** The hits that something alive remembers. The core has them, so every question goes there. */
public final class HostCombatTracker implements CombatTracker {
    private static final Fight NOTHING = new Fight(false, false, 0, 0, List.of());
    /** Shorter falls are not worth a word. */
    private static final float DEEP = 5;
    private static final Map<Material, FallLocationType> CLIMBED = Map.of(
            Material.LADDER, FallLocationType.LADDER,
            Material.VINE, FallLocationType.VINES,
            Material.WEEPING_VINES, FallLocationType.WEEPING_VINES,
            Material.WEEPING_VINES_PLANT, FallLocationType.WEEPING_VINES,
            Material.TWISTING_VINES, FallLocationType.TWISTING_VINES,
            Material.TWISTING_VINES_PLANT, FallLocationType.TWISTING_VINES,
            Material.SCAFFOLDING, FallLocationType.SCAFFOLDING);

    private final HostLiving owner;

    HostCombatTracker(HostLiving owner) {
        this.owner = owner;
    }

    private Fight fight() {
        return owner.isGone() ? NOTHING : Live.core().entityFight(owner.getEntityId());
    }

    @Override
    public LivingEntity getEntity() {
        return owner;
    }

    @Override
    public List<CombatEntry> getCombatEntries() {
        List<CombatEntry> entries = new ArrayList<>();
        for (Pain pain : fight().pains()) {
            Entity by = Live.entities().byId(pain.by());
            Entity direct = pain.direct() == Entities.NOBODY ? by : Live.entities().byId(pain.direct());
            Location at = pain.at() == null ? null : Places.toJava(pain.at());
            entries.add(new HostCombatEntry(DamageSources.of(Registries.DAMAGE.get(pain.type()), by, direct, at), pain.amount(),
                    null, pain.fallen()));
        }
        return entries;
    }

    @Override
    public void setCombatEntries(List<CombatEntry> entries) {
        List<Pain> pains = entries.stream().map(HostCombatTracker::toWire).toList();
        if (!owner.isGone()) {
            Live.core().entitySetFight(owner.getEntityId(), pains);
        }
    }

    private static Pain toWire(CombatEntry entry) {
        DamageSource source = entry.getDamageSource();
        Location at = source.getDamageLocation();
        Loc place = at == null || at.getWorld() == null ? null : Places.toWire(at);
        return new Pain(Registries.DAMAGE.of(source.getDamageType()), Entities.idOf(source.getCausingEntity()),
                Entities.idOf(source.getDirectEntity()), place, entry.getDamage(), entry.getFallDistance());
    }

    @Override
    public void addCombatEntry(CombatEntry entry) {
        List<CombatEntry> entries = getCombatEntries();
        entries.add(entry);
        setCombatEntries(entries);
    }

    @Override
    public void resetCombatState() {
        setCombatEntries(List.of());
    }

    @Override
    public CombatEntry computeMostSignificantFall() {
        CombatEntry deepest = null;
        for (CombatEntry entry : getCombatEntries()) {
            boolean isFall = entry.getDamageSource().getDamageType() == DamageType.FALL && entry.getFallDistance() > DEEP;
            if (isFall && (deepest == null || entry.getFallDistance() > deepest.getFallDistance())) {
                deepest = entry;
            }
        }
        return deepest;
    }

    @Override
    public boolean isInCombat() {
        return fight().fighting();
    }

    @Override
    public boolean isTakingDamage() {
        return fight().hurting();
    }

    @Override
    public int getCombatDuration() {
        return fight().ticks();
    }

    /** New in 26.3. */
    public int getLastDamageTime() {
        return fight().last();
    }

    @Override
    public Component getDeathMessage() {
        Component name = owner.teamDisplayName();
        List<CombatEntry> entries = getCombatEntries();
        if (entries.isEmpty()) {
            return Component.translatable("death.attack.generic", name);
        }
        if (computeMostSignificantFall() != null) {
            return Component.translatable("death.fell.accident.generic", name);
        }
        DamageSource last = entries.getLast().getDamageSource();
        String message = "death.attack." + last.getDamageType().getTranslationKey();
        Entity by = last.getCausingEntity() == null ? last.getDirectEntity() : last.getCausingEntity();
        return by == null ? Component.translatable(message, name) : Component.translatable(message, name, by.teamDisplayName());
    }

    @Override
    public FallLocationType calculateFallLocationType() {
        FallLocationType climbed = CLIMBED.get(owner.getLocation().getBlock().getType());
        return climbed == null && owner.isInWater() ? FallLocationType.WATER : climbed;
    }
}
