package gopher.nms;

import java.util.AbstractSet;
import java.util.Iterator;
import java.util.Set;

/** The goals of a mob as plugins get them. Some change the set itself, also on other threads, and then somebody has to hear of it. */
final class GoalSet extends AbstractSet<Object> {
    private final Set<Object> goals;
    private final Runnable changed;

    GoalSet(Set<Object> goals, Runnable changed) {
        this.goals = goals;
        this.changed = changed;
    }

    boolean shows(Set<?> others) {
        return goals == others;
    }

    private boolean tell(boolean isChange) {
        if (isChange) {
            changed.run();
        }
        return isChange;
    }

    @Override
    public boolean add(Object goal) {
        synchronized (goals) {
            return tell(goals.add(goal));
        }
    }

    @Override
    public boolean remove(Object goal) {
        synchronized (goals) {
            return tell(goals.remove(goal));
        }
    }

    @Override
    public void clear() {
        synchronized (goals) {
            goals.clear();
            tell(true);
        }
    }

    @Override
    public boolean contains(Object goal) {
        return goals.contains(goal);
    }

    @Override
    public int size() {
        return goals.size();
    }

    @Override
    public Iterator<Object> iterator() {
        Iterator<Object> each = goals.iterator();
        return new Iterator<>() {
            @Override
            public boolean hasNext() {
                return each.hasNext();
            }

            @Override
            public Object next() {
                return each.next();
            }

            @Override
            public void remove() {
                synchronized (goals) {
                    each.remove();
                    tell(true);
                }
            }
        };
    }
}
