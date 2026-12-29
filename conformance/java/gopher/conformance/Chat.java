package gopher.conformance;

import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.spec.X509EncodedKeySpec;
import java.util.Base64;
import java.util.BitSet;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;

/** Decides like the client whether players have said what they seem to say, and signs the same words with a key of its own. */
final class Chat {
    /** Holds the public key of the account service. Without it nobody asks who vouches for the keys of players. */
    private static final String ACCOUNT_KEY = "CONFORMANCE_ACCOUNT_KEY";
    private static final String CHAT = "network.chat.";
    private static final int WIDTH = 20;
    private static final int KEY_BITS = 2048;

    private record Speaker(UUID session, Object validator, Object encoder) {
    }

    private final boolean enforced;
    private final Object account = accountKey();
    private final KeyPair own;
    private final Object cache = Reflect.callStatic(Reflect.game(CHAT + "MessageSignatureCache"), "createDefault");
    private final Object tracker = Reflect.construct(Reflect.game(CHAT + "LastSeenMessagesTracker"), WIDTH);
    private final Set<UUID> listed = new HashSet<>();
    private final Map<UUID, Speaker> speakers = new HashMap<>();
    private int next;

    Chat(Object login) throws GeneralSecurityException {
        enforced = (Boolean) Reflect.call(login, "enforcesSecureChat");
        KeyPairGenerator keys = KeyPairGenerator.getInstance("RSA");
        keys.initialize(KEY_BITS);
        own = keys.generateKeyPair();
    }

    private static Object accountKey() {
        String key = System.getenv(ACCOUNT_KEY);
        Class<?> validator = Reflect.game("util.SignatureValidator");
        if (key == null) {
            return Reflect.constant(validator, "NO_VALIDATION");
        }
        try {
            return Reflect.callStatic(validator, "from",
                    KeyFactory.getInstance("RSA").generatePublic(new X509EncodedKeySpec(Base64.getDecoder().decode(key))), "SHA1withRSA");
        } catch (GeneralSecurityException e) {
            throw new IllegalArgumentException(ACCOUNT_KEY, e);
        }
    }

    /** Takes the keys of players from the list of players. */
    void meet(Object packet) {
        String actions = Reflect.call(packet, "actions").toString();
        boolean adds = actions.contains("ADD_PLAYER");
        boolean keys = actions.contains("INITIALIZE_CHAT");
        for (Object entry : (List<?>) Reflect.call(packet, "entries")) {
            UUID player = (UUID) Reflect.call(entry, "profileId");
            if (adds && listed.add(player)) {
                speakers.remove(player);
            } else if (!listed.contains(player)) {
                continue;
            }
            Object data = unwrap(Reflect.call(entry, "chatSession"));
            if (keys && data == null) {
                speakers.remove(player);
            } else if (keys) {
                speakers.put(player, speaker(player, data));
            }
        }
    }

    void forget(Object packet) {
        for (Object player : (List<?>) Reflect.call(packet, "profileIds")) {
            listed.remove(player);
            speakers.remove(player);
        }
    }

    private Speaker speaker(UUID player, Object data) {
        Class<?> publicKey = Reflect.game("world.entity.player.ProfilePublicKey");
        UUID session = (UUID) Reflect.call(data, "sessionId");
        Object key = Reflect.callStatic(publicKey, "createValidated", account, player, Reflect.call(data, "profilePublicKey"));
        Object remote = Reflect.construct(Reflect.game(CHAT + "RemoteChatSession"), session, key);
        Object chain = Reflect.construct(Reflect.game(CHAT + "SignedMessageChain"), player, session);
        return new Speaker(session, Reflect.call(remote, "createMessageValidator", Reflect.constant(publicKey, "EXPIRY_GRACE_PERIOD")),
                Reflect.call(chain, "encoder", Reflect.callStatic(Reflect.game("util.Signer"), "from", own.getPrivate(), "SHA256withRSA")));
    }

    /** Null for a message that nobody has signed. */
    Map<String, Object> hear(Object packet) {
        UUID sender = (UUID) Reflect.call(packet, "sender");
        Object index = Reflect.call(packet, "globalIndex");
        if (!index.equals(next++)) {
            throw new IllegalStateException("message " + index + " comes instead of " + (next - 1));
        }
        if (!listed.contains(sender)) {
            throw new IllegalStateException("the client does not know the player");
        }
        Object body = ((Optional<?>) Reflect.call(Reflect.call(packet, "body"), "unpack", cache))
                .orElseThrow(() -> new IllegalStateException("it names a message that the client does not remember"));
        Object signature = unwrap(Reflect.call(packet, "signature"));
        Speaker speaker = speakers.get(sender);
        if (signature == null) {
            if (enforced || speaker != null) {
                throw new IllegalStateException("the client wants a signature");
            }
            return null;
        }
        if (speaker == null) {
            throw new IllegalStateException("the client does not know the key of the player");
        }
        Object link = Reflect.construct(Reflect.game(CHAT + "SignedMessageLink"), Reflect.call(packet, "index"), sender, speaker.session);
        Object message = Reflect.construct(Reflect.game(CHAT + "PlayerChatMessage"), link, signature, body,
                Reflect.callStatic(Reflect.game(CHAT + "Component"), "empty"), Reflect.call(packet, "filterMask"));
        if (Reflect.call(speaker.validator, "updateAndValidate", message) == null) {
            throw new IllegalStateException("the client does not trust the signature");
        }
        Reflect.call(cache, "push", body, signature);
        Reflect.call(tracker, "addPending", signature, true);
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("signature", base64((byte[]) Reflect.call(Reflect.call(speaker.encoder, "pack", body), "bytes")));
        out.put("key", base64(own.getPublic().getEncoded()));
        if (((String) Reflect.call(body, "content")).endsWith("?")) {
            answer(out);
        }
        return out;
    }

    /** Adds what the client would say about the messages that it has seen, if it wrote something now. */
    private void answer(Map<String, Object> out) {
        Object update = Reflect.call(Reflect.call(tracker, "generateAndApplyUpdate"), "update");
        out.put("passed", Reflect.call(update, "offset"));
        long[] shown = ((BitSet) Reflect.call(update, "acknowledged")).toLongArray();
        out.put("shown", shown.length == 0 ? 0L : shown[0]);
        out.put("sum", (int) (Byte) Reflect.call(update, "checksum"));
    }

    private static String base64(byte[] bytes) {
        return Base64.getEncoder().encodeToString(bytes);
    }

    /** Some versions wrap what may be missing. */
    private static Object unwrap(Object value) {
        return value instanceof Optional<?> optional ? optional.orElse(null) : value;
    }
}
