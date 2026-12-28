package gopher.value.block;

import gopher.value.Values;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.List;
import org.bukkit.inventory.ItemStack;

/** What the tool component of a stack says about blocks. The first rule that names a block and the answer wins. */
record ToolRules(Compound tool) {
    static ToolRules of(ItemStack stack) {
        Object tool = stack == null || stack.isEmpty() ? null : Stacks.unwrap(stack).component("minecraft:tool");
        return new ToolRules(tool instanceof Compound rules ? rules : Compound.EMPTY);
    }

    private Object first(String block, String answer) {
        for (Object element : tool.list("rules")) {
            Compound rule = (Compound) element;
            if (rule.has(answer) && names(rule.get("blocks"), block)) {
                return rule.get(answer);
            }
        }
        return null;
    }

    private static boolean names(Object blocks, String block) {
        if (blocks instanceof String name) {
            return name.startsWith("#")
                    ? Values.current().host().pack().tags("block").get(name.substring(1)).contains(block)
                    : name.equals(block);
        }
        return blocks instanceof List<?> list && list.contains(block);
    }

    boolean isCorrectFor(String block) {
        return first(block, "correct_for_drops") instanceof Number correct && correct.byteValue() != 0;
    }

    float speedOn(String block) {
        return first(block, "speed") instanceof Number speed
                ? speed.floatValue() : (float) tool.decimal("default_mining_speed", 1);
    }
}
