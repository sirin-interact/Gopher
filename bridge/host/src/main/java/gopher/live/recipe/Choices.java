package gopher.live.recipe;

import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.RecipeChoice;

/** Ingredients about which a plugin decides itself. The core asks by their number. */
public final class Choices {
    private static final List<RecipeChoice> KNOWN = new CopyOnWriteArrayList<>();

    private Choices() {}

    static synchronized int number(RecipeChoice choice) {
        int known = KNOWN.indexOf(choice);
        if (known < 0) {
            KNOWN.add(choice);
            known = KNOWN.size() - 1;
        }
        return known;
    }

    public static boolean fits(int number, ItemStack item) {
        return number >= 0 && number < KNOWN.size() && KNOWN.get(number).test(item);
    }
}
