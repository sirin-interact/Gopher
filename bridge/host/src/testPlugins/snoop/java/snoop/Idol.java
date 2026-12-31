package snoop;

import net.minecraft.world.entity.decoration.ArmorStand;
import net.minecraft.world.level.Level;

/** Leaves even its ticks to the game. */
public final class Idol extends ArmorStand {
    public Idol(Level level, double x, double y, double z) {
        super(level, x, y, z);
    }
}
