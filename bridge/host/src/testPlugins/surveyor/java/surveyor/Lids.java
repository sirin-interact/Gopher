package surveyor;

import org.bukkit.block.Chest;

/** A chest into which somebody looks. */
final class Lids extends Part {
    @Override
    void survey(int x, int y, int z) {
        Chest chest = (Chest) world.getBlockAt(x, y, z).getState();
        boolean before = chest.isOpen();
        chest.close();
        say("lid", before, chest.isOpen(), chest.getInventory().getViewers().size());
        chest.open();
        boolean again = chest.isOpen();
        chest.close();
        say("lid again", again, chest.isOpen());
    }
}
