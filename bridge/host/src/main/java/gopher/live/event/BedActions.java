package gopher.live.event;

import io.papermc.paper.block.bed.BedEnterAction;
import io.papermc.paper.block.bed.BedEnterProblem;
import io.papermc.paper.block.bed.BedRuleResult;
import net.kyori.adventure.text.Component;
import org.bukkit.event.player.PlayerBedEnterEvent.BedEnterResult;

/** What stands in the way of a sleep. */
public record BedActions(BedRuleResult canSleep, BedRuleResult canSetSpawn, BedEnterProblem problem, Component errorMessage) implements BedEnterAction {
    static BedEnterAction of(BedEnterResult result) {
        return of(result, result == BedEnterResult.NOT_POSSIBLE_NOW);
    }

    /** With light nobody may sleep, also when a plugin puts somebody to bed. Nothing speaks against that one. */
    static BedEnterAction of(BedEnterResult result, boolean light) {
        BedRuleResult sleep = light ? BedRuleResult.TOO_MUCH_LIGHT : BedRuleResult.ALLOWED;
        return switch (result) {
            case OK -> new BedActions(sleep, BedRuleResult.ALLOWED, null, null);
            case NOT_POSSIBLE_HERE -> new BedActions(BedRuleResult.NEVER, BedRuleResult.NEVER, null, null);
            case NOT_POSSIBLE_NOW -> new BedActions(BedRuleResult.TOO_MUCH_LIGHT, BedRuleResult.ALLOWED, null,
                    Component.translatable("block.minecraft.bed.no_sleep"));
            case TOO_FAR_AWAY -> stopped(sleep, BedEnterProblem.TOO_FAR_AWAY);
            case OBSTRUCTED -> stopped(sleep, BedEnterProblem.OBSTRUCTED);
            case NOT_SAFE -> stopped(sleep, BedEnterProblem.NOT_SAFE);
            case EXPLOSION -> stopped(sleep, BedEnterProblem.EXPLOSION);
            default -> stopped(sleep, BedEnterProblem.OTHER);
        };
    }

    private static BedEnterAction stopped(BedRuleResult sleep, BedEnterProblem problem) {
        return new BedActions(sleep, BedRuleResult.ALLOWED, problem, problem.errorMessage());
    }
}
