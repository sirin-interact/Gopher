package gopher.live.player;

import io.papermc.paper.mods.ModList;

/** Methods of connections that name a type which older versions of the API do not have. */
public final class NewerConnections {
    private NewerConnections() {}

    public static final class OfPlayer {
        private OfPlayer() {}

        public static ModList getModList(HostConnection self) {
            return NewerPlayer.getModList((HostPlayer) self.getPlayer());
        }
    }

    public static final class OfGuest {
        private OfGuest() {}

        public static ModList getModList(HostGuest.Configuration self) {
            return Mods.of(self.told(NewerPlayer.MODS));
        }
    }
}
