package gopher.live.player;

import java.time.Instant;
import java.util.UUID;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.text.Component;

/** What a player has said and signed. */
public record PlayerMessage(Identity identity, Instant timestamp, long salt, Signature signature, String message)
        implements SignedMessage {
    public PlayerMessage(UUID player, long time, long salt, byte[] proof, String message) {
        this(Identity.identity(player), Instant.ofEpochMilli(time), salt, SignedMessage.signature(proof), message);
    }

    @Override
    public Component unsignedContent() {
        return null;
    }
}
