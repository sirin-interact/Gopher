package gopher.value.damage;

import io.papermc.paper.world.damagesource.CombatEntry;
import io.papermc.paper.world.damagesource.FallLocationType;
import org.bukkit.damage.DamageSource;

/** One hit. The place is what somebody fell from, or null. */
public record HostCombatEntry(DamageSource getDamageSource, float getDamage, FallLocationType getFallLocationType, float getFallDistance)
        implements CombatEntry {}
