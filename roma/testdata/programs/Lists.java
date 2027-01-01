// List implementations, views, iterators and Collections helpers.
import java.util.ArrayDeque;
import java.util.Arrays;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Iterator;
import java.util.LinkedList;
import java.util.List;
import java.util.ListIterator;
import java.util.Random;

public class Lists {
    static class ListsItem implements Comparable<ListsItem> {
        final int rank;

        ListsItem(int rank) {
            this.rank = rank;
        }

        public int compareTo(ListsItem other) {
            return Integer.compare(rank, other.rank);
        }

        public String toString() {
            return "item" + rank;
        }
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void run(String label, Runnable body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        arrayList();
        arrayListGrowth();
        immutableLists();
        subListViews();
        linkedLists();
        arrayDeques();
        iteration();
        collectionsHelpers();
        System.out.println("lists.done: 1");
    }

    static void arrayList() {
        List<String> list = new ArrayList<>();
        i("arraylist.empty.size", list.size());
        i("arraylist.empty.isEmpty", list.isEmpty() ? 1 : 0);
        i("arraylist.empty.get", list.isEmpty() ? 0 : 1);
        run("arraylist.empty.get.index", () -> s("arraylist.empty.get.index", list.get(0)));
        run("arraylist.empty.set", () -> list.set(0, "a"));
        run("arraylist.empty.remove", () -> s("arraylist.empty.remove", list.remove(0)));
        run("arraylist.empty.first", () -> s("arraylist.empty.first", list.get(0)));
        list.add("c");
        list.add("a");
        list.add("c");
        i("arraylist.size", list.size());
        s("arraylist.index0", list.get(0));
        i("arraylist.indexOf", list.indexOf("a"));
        i("arraylist.lastIndexOf", list.lastIndexOf("c"));
        i("arraylist.indexOf.missing", list.indexOf("z"));
        b("arraylist.contains", list.contains("c"));
        b("arraylist.contains.missing", list.contains("z"));
        b("arraylist.contains.null", list.contains(null));
        i("arraylist.remove.occurrence", list.remove("c") ? 1 : 0);
        i("arraylist.size.after.remove", list.size());
        i("arraylist.remove.missing", list.remove("z") ? 1 : 0);
        list.set(0, "b");
        s("arraylist.after.set", list.get(0));
        list.add(0, "a");
        s("arraylist.inserted", list.toString());
        i("arraylist.toArray", list.toArray().length);
        i("arraylist.null.element", list.contains(null) ? 1 : 0);
        list.add(1, null);
        i("arraylist.hasNull", list.contains(null) ? 1 : 0);
        s("arraylist.withNull", list.toString());
        List<String> copy = new ArrayList<>(list);
        b("arraylist.equals.copy", copy.equals(list));
        List<String> other = new ArrayList<>(copy);
        b("arraylist.equals", other.equals(copy));
        copy.add("extra");
        b("arraylist.equals.changed", other.equals(copy));
        i("arraylist.equals.hash", copy.hashCode() == other.hashCode() ? 1 : 0);
        copy.clear();
        i("arraylist.cleared", copy.size());
        i("arraylist.clear.isEmpty", copy.isEmpty() ? 1 : 0);
        run("arraylist.clear.get", () -> s("arraylist.clear.get", copy.get(0)));
        List<Object> withNulls = new ArrayList<>();
        withNulls.add(null);
        withNulls.add(null);
        withNulls.add("x");
        i("arraylist.null.indexOf", withNulls.indexOf(null));
        i("arraylist.null.lastIndexOf", withNulls.lastIndexOf(null));
        b("arraylist.null.contains", withNulls.contains(null));
        i("arraylist.null.removeAll", withNulls.removeAll(withNulls) ? 1 : 0);
        s("arraylist.after.removeAll", withNulls.toString());
        List<String> filtered = new ArrayList<>(list);
        b("arraylist.removeAll", filtered.removeAll(copy));
        s("arraylist.removeAll.noop", filtered.toString());
    }

    static void arrayListGrowth() {
        ArrayList<Integer> ints = new ArrayList<>();
        for (int k = 0; k < 40; k++) {
            ints.add(k * k);
        }
        i("growth.size", ints.size());
        int sum = 0;
        for (int k = 0; k < ints.size(); k++) {
            sum += ints.get(k);
        }
        i("growth.sum", sum);
        ints.trimToSize();
        i("growth.trimmed", ints.size());
        ints.ensureCapacity(4);
        i("growth.ensure", ints.size());
        ints.add(0, -1);
        s("growth.head", ints.get(0));
        i("growth.head.size", ints.size());
        List<Integer> removed = new ArrayList<>(ints.subList(2, 6));
        s("growth.slice", removed.toString());
        List<Integer> reversed = new ArrayList<>();
        for (int k = ints.size() - 1; k >= 0; k--) {
            reversed.add(ints.get(k));
        }
        i("growth.reversed.first", reversed.get(0));
        i("growth.reversed.last", reversed.get(reversed.size() - 1));
        List<Integer> boxed = new ArrayList<>(4);
        for (int k = 0; k < 4; k++) {
            boxed.add(k);
        }
        s("growth.boxed", boxed.toString());
        boxed.add(Integer.MAX_VALUE);
        boxed.add(Integer.MIN_VALUE);
        s("growth.extremes", boxed.toString());
    }

    static void immutableLists() {
        List<String> fixed = List.of("a", "b", "c");
        i("fixedof.size", fixed.size());
        s("fixedof.toString", fixed.toString());
        b("fixedof.equals.arraylist", fixed.equals(new ArrayList<>(List.of("a", "b", "c"))));
        run("fixedof.set", () -> fixed.set(0, "z"));
        run("fixedof.add", () -> fixed.add("z"));
        run("fixedof.remove.obj", () -> i("fixedof.remove.obj", fixed.remove("a") ? 1 : 0));
        run("fixedof.clear", () -> fixed.clear());
        run("fixedof.remove.range", () -> fixed.remove(0));
        i("fixedof.size.after", fixed.size());
        run("fixedof.nullelement", () -> List.of("a", null));
        run("fixedof.nullindex", () -> s("fixedof.nullindex", fixed.get(3)));
        List<String> many = List.of("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11");
        i("fixedof.many.size", many.size());
        b("fixedof.many.equals", many.equals(List.of("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11")));
        List<Integer> numbers = List.of(3, 1, 2);
        b("fixedof.numbers", numbers.equals(List.of(3, 1, 2)));
        i("fixedof.contains", numbers.contains(2) ? 1 : 0);
        run("fixedof.contains.null", () -> b("fixedof.contains.null", numbers.contains(null)));
        List<String> fromCollection = List.copyOf(new ArrayList<>(List.of("a", "b")));
        s("fixedof.copyOf", fromCollection.toString());
        run("fixedof.copyOf.null", () -> s("fixedof.copyOf.null", List.copyOf(Arrays.asList("a", null))));
        List<String> duplicated = List.of("x", "x");
        i("fixedof.duplicated.size", duplicated.size());
        i("fixedof.duplicated.index", duplicated.indexOf("x"));
        i("fixedof.duplicated.lastIndexOf", duplicated.lastIndexOf("x"));
        List<String> built = new ArrayList<>(List.of("a"));
        List<String> withMore = new ArrayList<>();
        withMore.addAll(built);
        withMore.add("b");
        s("fixedof.addAll", withMore.toString());
        run("fixedof.addAll.to.fixed", () -> fixed.addAll(1, List.of("x", "y")));
        i("fixedof.size.after.addAll", fixed.size());
    }

    static void subListViews() {
        List<String> base = new ArrayList<>(List.of("a", "b", "c", "d", "e"));
        List<String> middle = base.subList(1, 3);
        s("sublist.middle", middle.toString());
        i("sublist.middle.size", middle.size());
        middle.set(0, "B");
        s("sublist.after.set", base.toString());
        b("sublist.contains", middle.contains("B"));
        i("sublist.indexOf", middle.indexOf("B"));
        middle.add("x");
        s("sublist.after.add", base.toString());
        run("sublist.structural", () -> base.add("f"));
        s("sublist.stale", base.toString());
        run("sublist.stale.view", () -> s("sublist.stale.view", middle.toString()));
        List<String> wide = new ArrayList<>(List.of("a", "b", "c", "d", "e"));
        List<String> head = wide.subList(0, 2);
        head.clear();
        s("sublist.after.clear", wide.toString());
        run("sublist.after.clear.use", () -> s("sublist.after.clear.use", head.toString()));
        List<String> tail = wide.subList(1, 3);
        tail.remove(0);
        s("sublist.after.remove", wide.toString());
        List<String> emptyView = wide.subList(1, 1);
        i("sublist.empty.size", emptyView.size());
        run("sublist.empty.get", () -> s("sublist.empty.get", emptyView.get(0)));
        run("sublist.bad.range", () -> s("sublist.bad.range", wide.subList(2, 1).toString()));
        run("sublist.too.far", () -> s("sublist.too.far", wide.subList(0, 99).toString()));
        run("sublist.negative", () -> s("sublist.negative", wide.subList(-1, 2).toString()));
        List<String> fromIndex = wide.subList(0, 1);
        List<String> overSub = fromIndex.subList(0, 1);
        s("sublist.nested", overSub.toString());
        overSub.set(0, "C");
        s("sublist.nested.writes", wide.toString());
        List<String> removed = new ArrayList<>(wide.subList(0, 2));
        run("sublist.copy.remove", () -> wide.subList(0, 2).remove(0));
        s("sublist.copied", removed.toString());
        run("sublist.addAll", () -> wide.subList(0, 0).addAll(List.of("z")));
        s("sublist.after.addAll", wide.toString());
        List<String> viewOfFixed = List.of("p", "q", "r").subList(1, 2);
        s("sublist.of.view", viewOfFixed.toString());
        run("sublist.of.set", () -> viewOfFixed.set(0, "Q"));
        s("sublist.of.stable", viewOfFixed.toString());
    }

    static void linkedLists() {
        LinkedList<String> linked = new LinkedList<>();
        i("linked.empty.size", linked.size());
        run("linked.empty.first", () -> s("linked.empty.first", linked.getFirst()));
        run("linked.empty.last", () -> s("linked.empty.last", linked.getLast()));
        run("linked.empty.poll.first", () -> s("linked.empty.poll.first", linked.pollFirst()));
        linked.addFirst("b");
        linked.addFirst("a");
        linked.addLast("c");
        s("linked.order", linked.toString());
        s("linked.first", linked.getFirst());
        s("linked.last", linked.getLast());
        s("linked.peek.first", linked.peekFirst());
        s("linked.element.first", linked.element());
        i("linked.remove.first", linked.removeFirst().length());
        s("linked.after.removeFirst", linked.toString());
        i("linked.remove.last", linked.removeLast().length());
        s("linked.after.removeLast", linked.toString());
        linked.addAll(List.of("x", "y", "z"));
        i("linked.remove.obj", linked.remove("y") ? 1 : 0);
        s("linked.after.remove", linked.toString());
        b("linked.contains", linked.contains("x"));
        i("linked.indexOf", linked.indexOf("z"));
        s("linked.set", linked.toString());
        linked.set(1, "Y");
        s("linked.after.set", linked.toString());
        s("linked.descending", linkedDesc(linked));
        ListIterator<String> iter = linked.listIterator(2);
        iter.previous();
        iter.set("P");
        iter.add("plus");
        s("linked.listIterator", linked.toString());
        ListIterator<String> back = linked.listIterator();
        StringBuilder trail = new StringBuilder();
        while (back.hasPrevious()) {
            trail.append(back.previous());
            trail.append(",");
        }
        s("linked.backward", trail.toString());
        linked.removeIf(word -> word.length() == 1);
        s("linked.removeIf", linked.toString());
        linked.removeIf(word -> word.equals("x"));
        s("linked.removeIf.two", linked.toString());
        List<String> drained = new LinkedList<>();
        List<String> source = new LinkedList<>(List.of("1", "2"));
        drained.addAll(source);
        s("linked.drained", drained.toString());
        i("linked.source", source.size());
        LinkedList<ListsItem> items = new LinkedList<>();
        items.add(new ListsItem(3));
        items.add(new ListsItem(1));
        items.add(new ListsItem(2));
        Collections.sort(items);
        s("linked.sorted", items.toString());
        s("linked.min", Collections.min(items));
        s("linked.max", Collections.max(items));
        i("linked.indexOfItem", items.indexOf(new ListsItem(2)));
        LinkedList<Integer> numbers = new LinkedList<>();
        for (int k = 5; k > 0; k--) {
            numbers.add(k);
        }
        Collections.reverse(numbers);
        s("linked.reversed", numbers.toString());
        numbers.addAll(1, List.of(0, 0));
        s("linked.addAll.index", numbers.toString());
    }

    static void arrayDeques() {
        ArrayDeque<String> deque = new ArrayDeque<>();
        i("deque.empty.size", deque.size());
        b("deque.empty.isEmpty", deque.isEmpty());
        s("deque.empty.peek", deque.peekFirst());
        s("deque.empty.poll", deque.pollFirst());
        run("deque.empty.remove", () -> s("deque.empty.remove", deque.removeFirst()));
        run("deque.empty.element", () -> s("deque.empty.element", deque.element()));
        deque.addLast("b");
        deque.addFirst("a");
        deque.addLast("c");
        s("deque.order", deque.toString());
        i("deque.size", deque.size());
        i("deque.indexOf", indexOfElement(deque, "c"));
        i("deque.lastIndexOf", indexOfElement(deque, "a"));
        b("deque.contains", deque.contains("b"));
        s("deque.peekFirst", deque.peekFirst());
        s("deque.peekLast", deque.peekLast());
        s("deque.getFirst", deque.getFirst());
        i("deque.pollFirst", deque.pollFirst().length());
        s("deque.after.poll", deque.toString());
        i("deque.pollLast", deque.pollLast().length());
        s("deque.after.pollLast", deque.toString());
        run("deque.addNull", () -> deque.addFirst(null));
        run("deque.offerNull", () -> b("deque.offerNull", deque.offer(null)));
        deque.add("d");
        s("deque.with.d", deque.toString());
        i("deque.remove.occurrence", deque.remove("d") ? 1 : 0);
        i("deque.remove.missing", deque.remove("zz") ? 1 : 0);
        s("deque.removeIf", deque.removeIf(word -> word.startsWith("a")) ? 1 : 0);
        s("deque.after.removeIf", deque.toString());
        ArrayDeque<String> stack = new ArrayDeque<>();
        stack.push("1");
        stack.push("2");
        stack.push("3");
        i("deque.stack.size", stack.size());
        s("deque.stack.pop", stack.pop());
        s("deque.stack.peek", stack.peek());
        i("deque.stack.iterator", stack.iterator().hasNext() ? 1 : 0);
        ArrayDeque<String> queue = new ArrayDeque<>();
        b("deque.queue.offer", queue.offer("first"));
        queue.offer("second");
        s("deque.queue.poll", queue.poll());
        b("deque.queue.contains", queue.contains("second"));
        ArrayDeque<Integer> growing = new ArrayDeque<>();
        for (int k = 0; k < 200; k++) {
            growing.addLast(k);
            if (k % 7 == 0) {
                growing.removeFirst();
            }
        }
        i("deque.growing.size", growing.size());
        i("deque.growing.first", growing.getFirst());
        i("deque.growing.last", growing.getLast());
        ArrayDeque<String> full = new ArrayDeque<>();
        for (int k = 0; k < 64; k++) {
            full.addLast(String.valueOf(k));
        }
        s("deque.full.first", full.removeFirst());
        s("deque.full.last", full.removeLast());
        i("deque.full.size", full.size());
        StringBuilder desc = new StringBuilder();
        Iterator<String> descending = full.descendingIterator();
        while (descending.hasNext()) {
            desc.append(descending.next());
            desc.append(",");
        }
        s("deque.descending.first", desc.substring(0, 2));
        i("deque.descending.length", desc.length());
    }

    static void iteration() {
        List<String> list = new ArrayList<>(List.of("a", "b", "c"));
        StringBuilder forward = new StringBuilder();
        for (String word : list) {
            forward.append(word);
            forward.append(",");
        }
        s("iter.forward", forward.toString());
        StringBuilder backward = new StringBuilder();
        ListIterator<String> iter = list.listIterator(list.size());
        while (iter.hasPrevious()) {
            backward.append(iter.previous());
            backward.append(",");
        }
        s("iter.backward", backward.toString());
        ListIterator<String> mixed = list.listIterator();
        mixed.next();
        mixed.add("a0");
        mixed.next();
        mixed.set("B");
        mixed.next();
        mixed.remove();
        s("iter.mixed", list.toString());
        List<String> again = new ArrayList<>(List.of("a", "b"));
        run("iter.foradd", () -> {
            for (String word : again) {
                again.add(word + "!");
            }
        });
        i("iter.foradd.size", again.size());
        List<String> plain = new ArrayList<>(List.of("a", "b"));
        run("iter.plain.add", () -> {
            Iterator<String> walk = plain.iterator();
            walk.next();
            plain.add("c");
            s("iter.plain.value", walk.next());
        });
        i("iter.plain.size", plain.size());
        List<String> removable = new ArrayList<>(List.of("a", "b", "c", "d"));
        Iterator<String> walk = removable.iterator();
        while (walk.hasNext()) {
            walk.next();
            if (walk.hasNext()) {
                walk.next();
            }
            walk.remove();
        }
        s("iter.remove.everySecond", removable.toString());
        List<Integer> numbers = new ArrayList<>(List.of(1, 2, 3, 4));
        Iterator<Integer> counter = numbers.iterator();
        counter.next();
        counter.remove();
        run("iter.remove.twice", () -> {
            counter.remove();
        });
        s("iter.after.remove", numbers.toString());
        i("iter.hasNext.count", countForward(numbers.iterator()));
        List<String> linked = new LinkedList<>(List.of("a", "b", "c"));
        run("iter.linked.add", () -> {
            Iterator<String> step = linked.iterator();
            step.next();
            linked.add("z");
            s("iter.linked.value", step.next());
        });
        s("iter.linked.result", linked.toString());
        List<String> view = new ArrayList<>(List.of("a", "b", "c", "d"));
        List<String> window = view.subList(1, 3);
        Iterator<String> windowIter = window.iterator();
        windowIter.next();
        window.set(0, "B");
        s("iter.window.set", view.toString());
        windowIter.remove();
        s("iter.window.remove", view.toString());
        run("iter.window.stale", () -> s("iter.window.stale", view.toString()));
        List<String> forEachLeft = new ArrayList<>(List.of("a", "b"));
        run("iter.forEachLeft", () -> {
            ListIterator<String> left = forEachLeft.listIterator();
            while (left.hasNext()) {
                left.previous();
            }
        });
    }

    static void collectionsHelpers() {
        List<Integer> sorted = new ArrayList<>(List.of(5, 3, 9, 1, 3));
        Collections.sort(sorted);
        s("coll.sort", sorted.toString());
        Collections.sort(sorted, Collections.reverseOrder());
        s("coll.sort.reverse", sorted.toString());
        List<ListsItem> items = new ArrayList<>(List.of(new ListsItem(5), new ListsItem(2)));
        Collections.sort(items);
        s("coll.sort.comparable", items.toString());
        Collections.sort(items, (left, right) -> right.rank - left.rank);
        s("coll.sort.comparator", items.toString());
        run("coll.sort.nulls", () -> {
            List<String> withNull = new ArrayList<>(Arrays.asList("a", null));
            Collections.sort(withNull);
            s("coll.sort.nulls", withNull.toString());
        });
        List<Integer> stable = new ArrayList<>(List.of(4, 3, 4, 1, 4, 3));
        Collections.sort(stable);
        s("coll.sort.duplicates", stable.toString());
        List<String> words = new ArrayList<>(List.of("pear", "apple", "fig"));
        Collections.sort(words);
        s("coll.sort.strings", words.toString());
        Collections.reverse(words);
        s("coll.reverse", words.toString());
        Collections.rotate(words, 1);
        s("coll.rotate", words.toString());
        Collections.swap(words, 0, 2);
        s("coll.swap", words.toString());
        Collections.shuffle(words, new Random(42));
        s("coll.shuffle", words.toString());
        Collections.fill(words, "x");
        s("coll.fill", words.toString());
        List<String> copied = new ArrayList<>(Collections.nCopies(words.size(), ""));
        Collections.copy(copied, words);
        s("coll.copy", copied.toString());
        List<String> smallDest = new ArrayList<>(Collections.nCopies(1, ""));
        run("coll.copy.short", () -> Collections.copy(smallDest, words));
        s("coll.frequency", Collections.frequency(words, "x"));
        i("coll.max", Collections.max(sorted));
        i("coll.min", Collections.min(sorted));
        i("coll.min.empty", emptyMin());
        s("coll.max.comparator", Collections.max(words, Collections.reverseOrder()));
        b("coll.equals", Collections.disjoint(List.of(1, 2), List.of(3)));
        b("coll.disjoint", Collections.disjoint(List.of(1, 2), List.of(2, 3)));
        List<Integer> replaced = new ArrayList<>(List.of(1, 2, 3));
        replaced.replaceAll(value -> value * 10);
        s("coll.replaceAll", replaced.toString());
        List<Integer> nCopies = Collections.nCopies(4, 7);
        s("coll.nCopies", nCopies.toString());
        run("coll.nCopies.set", () -> nCopies.set(0, 8));
        s("coll.nCopies.after", nCopies.toString());
        i("coll.nCopies.indexOf", nCopies.indexOf(7));
        s("coll.singletonList", Collections.singletonList("only").toString());
        run("coll.singleton.set", () -> Collections.singletonList("only").set(0, "two"));
        i("coll.emptyList.size", Collections.emptyList().size());
        run("coll.emptyList.add", () -> Collections.emptyList().add("a"));
        b("coll.emptyList.equals", Collections.emptyList().equals(List.of()));
        b("coll.emptyList.equals.list", Collections.emptyList().equals(new ArrayList<>()));
        i("coll.binarySearch.hit", Collections.binarySearch(sorted, 3));
        i("coll.binarySearch.miss", Collections.binarySearch(sorted, 4));
        i("coll.binarySearch.low", Collections.binarySearch(sorted, -1));
        i("coll.binarySearch.high", Collections.binarySearch(sorted, 100));
        List<String> unsorted = new ArrayList<>(List.of("c", "a", "b"));
        i("coll.binarySearch.unsorted", Collections.binarySearch(unsorted, "b"));
        List<String> unmodifiable = Collections.unmodifiableList(new ArrayList<>(List.of("a", "b")));
        s("coll.unmodifiable", unmodifiable.toString());
        run("coll.unmodifiable.set", () -> unmodifiable.set(0, "z"));
        run("coll.unmodifiable.clear", () -> unmodifiable.clear());
        i("coll.unmodifiable.size", unmodifiable.size());
        List<String> synced = Collections.synchronizedList(new ArrayList<>(List.of("a", "b")));
        s("coll.synchronized", synced.toString());
        synced.add("c");
        i("coll.synchronized.size", synced.size());
        List<Integer> checked = Collections.checkedList(new ArrayList<>(), Integer.class);
        checked.add(3);
        i("coll.checked.size", checked.size());
        run("coll.checked.wrong", () -> addText(checked));
        List<ListsItem> ordered = new ArrayList<>(List.of(new ListsItem(1)));
        i("coll.binarySearch.items", Collections.binarySearch(ordered, new ListsItem(2)));
        List<String> empty = new ArrayList<>();
        Collections.reverse(empty);
        i("coll.reverse.empty", empty.size());
        Collections.shuffle(empty, new Random(7));
        i("coll.shuffle.empty", empty.size());
        i("coll.frequency.empty", Collections.frequency(empty, "a"));
    }

    static int emptyMin() {
        List<Integer> empty = new ArrayList<>();
        try {
            return Collections.max(empty);
        } catch (Throwable t) {
            err("coll.max.empty", t);
            return -1;
        }
    }

    @SuppressWarnings("unchecked")
    static void addText(List checked) {
        checked.add("text");
    }

    static int countForward(Iterator<Integer> iter) {
        int count = 0;
        while (iter.hasNext()) {
            iter.next();
            count++;
        }
        return count;
    }

    static int indexOfElement(ArrayDeque<String> deque, String wanted) {
        int index = 0;
        int found = -1;
        Iterator<String> iter = deque.iterator();
        while (iter.hasNext()) {
            if (iter.next().equals(wanted)) {
                found = index;
            }
            index++;
        }
        return found;
    }

    static String linkedDesc(LinkedList<String> linked) {
        StringBuilder out = new StringBuilder();
        Iterator<String> iter = linked.descendingIterator();
        while (iter.hasNext()) {
            out.append(iter.next());
            out.append(",");
        }
        return out.toString();
    }
}