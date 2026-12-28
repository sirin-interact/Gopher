package gopher.live.event;

import gopher.value.data.DialogCallbacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import io.papermc.paper.connection.PlayerCommonConnection;
import io.papermc.paper.dialog.DialogResponseView;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.nbt.api.BinaryTagHolder;

/** A player has used something that a plugin has made clickable. Plugins call its methods by reflection as well. */
public final class CustomClick extends PlayerCustomClickEvent {
    /** Null when the click carries nothing. */
    private final Object payload;

    CustomClick(Key identifier, PlayerCommonConnection connection, Object payload) {
        super(identifier, connection);
        this.payload = payload;
    }

    @Override
    public BinaryTagHolder getTag() {
        return payload == null ? null : BinaryTagHolder.binaryTagHolder(Snbt.print(payload));
    }

    @Override
    public DialogResponseView getDialogResponseView() {
        return payload instanceof Compound answers ? DialogCallbacks.response(answers) : null;
    }
}
