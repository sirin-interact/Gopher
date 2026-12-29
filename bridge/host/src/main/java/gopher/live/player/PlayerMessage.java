package gopher.live.player;

import java.time.Instant;
import java.util.UUID;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.text.Component;

/** What a player has said and signed. The unsigned content is null when it looks as it was typed. */
public record PlayerMessage(Identity identity, Instant timestamp, long salt, Signature signature, String message,
                            Component unsignedContent)
        implements SignedMessage {
    public PlayerMessage(UUID player, long time, long salt, byte[] proof, String message, Component shown) {
        this(Identity.identity(player), Instant.ofEpochMilli(time), salt, SignedMessage.signature(proof), message, shown);
    }
}
