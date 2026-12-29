package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import java.util.UUID;

/** Where profiles are looked up. Every answer may be null. */
public interface ProfileSource {
    /** Answers at once with what is known here. Either the id or the name may be null. */
    PlayerProfile cached(UUID id, String name);

    /** Asks whoever knows the id of a name. This blocks. */
    UUID idOf(String name);

    /** Asks whoever knows everything about somebody. This blocks. */
    PlayerProfile find(UUID id);
}
