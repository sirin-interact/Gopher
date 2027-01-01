package gopher.live.entity;

import io.papermc.paper.math.Angle;
import org.bukkit.Location;

/** Methods of entities that name a type which older versions of the API do not have. */
public final class NewerBeing {
    private static final float STEEPEST = 90;

    private NewerBeing() {}

    public static void setRotation(HostEntity self, Angle yaw, Angle pitch) {
        Location at = self.getLocation();
        self.turn(yaw.relative() ? at.getYaw() + yaw.degrees() : yaw.degrees(),
                pitch.relative() ? Math.clamp(at.getPitch() + pitch.degrees(), -STEEPEST, STEEPEST) : pitch.degrees(),
                Teleports.turn(yaw.relative(), pitch.relative()));
    }
}
