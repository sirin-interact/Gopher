package gopher.boot;

import gopher.synth.HostObject;
import io.papermc.paper.block.bed.BedEnterProblem;
import net.kyori.adventure.text.Component;

/** The reasons for not getting into a bed. The service interface is package-private, the shape is enough. */
public class BedProblems {
    static final String SERVICE = "io.papermc.paper.block.bed.BedEnterActionBridge";

    private static BedEnterProblem problem(Component message) {
        return HostContext.current().synthesizer()
                .create(BedEnterProblem.class.getName(), new State(message), Traits.class.getName());
    }

    private static BedEnterProblem problem(String key) {
        return problem(Component.translatable(key));
    }

    public BedEnterProblem createTooFarAwayProblem() {
        return problem("block.minecraft.bed.too_far_away");
    }

    public BedEnterProblem createObstructedProblem() {
        return problem("block.minecraft.bed.obstructed");
    }

    public BedEnterProblem createNotSafeProblem() {
        return problem("block.minecraft.bed.not_safe");
    }

    public BedEnterProblem createExplosionProblem() {
        return problem((Component) null);
    }

    public BedEnterProblem createOtherProblem() {
        return problem((Component) null);
    }

    record State(Component message) {}

    public static final class Traits {
        private Traits() {}

        public static Component errorMessage(Object self) {
            State state = HostObject.stateOf(self);
            return state.message();
        }
    }
}
