package snoop;

import net.minecraft.world.entity.LivingEntity;
import org.bukkit.craftbukkit.CraftServer;
import org.bukkit.craftbukkit.entity.CraftLivingEntity;

/** What libraries for pets and characters show to other plugins in place of their beings. */
public final class Mask extends CraftLivingEntity {
    public Mask(CraftServer server, LivingEntity entity) {
        super(server, entity);
    }

    /** Hides the method of its parent. */
    public String getName() {
        return "Mask";
    }
}
