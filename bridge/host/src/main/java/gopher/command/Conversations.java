package gopher.command;

import java.util.ArrayDeque;
import java.util.Deque;
import org.bukkit.conversations.Conversation;
import org.bukkit.conversations.ConversationAbandonedEvent;
import org.bukkit.conversations.ManuallyAbandonedConversationCanceller;

/** The conversations of one sender. Only the first one receives input, the others wait their turn. */
public final class Conversations {
    private final Deque<Conversation> queue = new ArrayDeque<>();

    public synchronized boolean active() {
        return !queue.isEmpty();
    }

    /** Whether ordinary messages have to be held back while the current conversation lasts. */
    public synchronized boolean modal() {
        return !queue.isEmpty() && queue.peekFirst().isModal();
    }

    public synchronized boolean begin(Conversation conversation) {
        if (queue.contains(conversation)) {
            return false;
        }
        queue.addLast(conversation);
        if (queue.size() == 1) {
            conversation.begin();
            conversation.outputNextPrompt();
        }
        return true;
    }

    public synchronized void accept(String input) {
        if (!queue.isEmpty()) {
            queue.peekFirst().acceptInput(input);
        }
    }

    public void abandon(Conversation conversation) {
        abandon(conversation, new ConversationAbandonedEvent(conversation, new ManuallyAbandonedConversationCanceller()));
    }

    public synchronized void abandon(Conversation conversation, ConversationAbandonedEvent details) {
        if (queue.isEmpty()) {
            return;
        }
        boolean current = queue.peekFirst() == conversation;
        if (!queue.remove(conversation)) {
            return;
        }
        conversation.abandon(details);
        if (current && !queue.isEmpty()) {
            queue.peekFirst().outputNextPrompt();
        }
    }

    public synchronized void abandonAll() {
        for (Conversation conversation : new ArrayDeque<>(queue)) {
            abandon(conversation);
        }
    }
}
