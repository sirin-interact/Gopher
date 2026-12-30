package gopher.live.event;

import io.papermc.paper.block.bed.BedEnterAction;
import io.papermc.paper.block.bed.BedEnterProblem;
import io.papermc.paper.block.bed.BedRuleResult;
import net.kyori.adventure.text.Component;
import org.bukkit.event.player.PlayerBedEnterEvent.BedEnterResult;

/** What stands in the way of a sleep. */
public record BedActions(BedRuleResult canSleep, BedRuleResult canSetSpawn, BedEnterProblem problem) implements BedEnterAction {
    static BedEnterAction of(BedEnterResult result) {
        return switch (result) {
            case OK -> new BedActions(BedRuleResult.ALLOWED, BedRuleResult.ALLOWED, null);
            case NOT_POSSIBLE_HERE -> new BedActions(BedRuleResult.NEVER, BedRuleResult.NEVER, null);
            case NOT_POSSIBLE_NOW -> new BedActions(BedRuleResult.TOO_MUCH_LIGHT, BedRuleResult.ALLOWED, null);
            case TOO_FAR_AWAY -> stopped(BedEnterProblem.TOO_FAR_AWAY);
            case OBSTRUCTED -> stopped(BedEnterProblem.OBSTRUCTED);
            case NOT_SAFE -> stopped(BedEnterProblem.NOT_SAFE);
            case EXPLOSION -> stopped(BedEnterProblem.EXPLOSION);
            default -> stopped(BedEnterProblem.OTHER);
        };
    }

    private static BedEnterAction stopped(BedEnterProblem problem) {
        return new BedActions(BedRuleResult.ALLOWED, BedRuleResult.ALLOWED, problem);
    }

    @Override
    public Component errorMessage() {
        if (problem != null) {
            return problem.errorMessage();
        }
        return canSleep == BedRuleResult.TOO_MUCH_LIGHT ? Component.translatable("block.minecraft.bed.no_sleep") : null;
    }
}
