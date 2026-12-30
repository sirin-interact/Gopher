package snoop;

import net.minecraft.world.entity.decoration.ArmorStand;
import net.minecraft.world.level.Level;

/** Counts its ticks and leaves everything else in them to the game. */
public final class Statue extends ArmorStand {
    int ticks;

    public Statue(Level level, double x, double y, double z) {
        super(level, x, y, z);
    }

    @Override
    public void tick() {
        ticks++;
        super.tick();
    }
}
