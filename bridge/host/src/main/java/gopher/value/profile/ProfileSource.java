package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import java.util.UUID;

/** Where profiles are looked up. Either the id or the name may be null, and so may the answer. */
public interface ProfileSource {
    /** Answers at once with what is known here. */
    PlayerProfile cached(UUID id, String name);

    /** Asks whoever knows. This blocks. */
    PlayerProfile find(UUID id, String name);
}
