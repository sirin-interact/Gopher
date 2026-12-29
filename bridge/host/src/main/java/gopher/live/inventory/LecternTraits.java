package gopher.live.inventory;

import gopher.live.Live;

/** The page of the book that a player reads. */
public final class LecternTraits {
    private LecternTraits() {}

    public static int getPage(HostView self) {
        return Live.core().viewPage(self.getPlayer().getEntityId());
    }

    public static void setPage(HostView self, int page) {
        Live.core().viewTurn(self.getPlayer().getEntityId(), page);
    }
}
