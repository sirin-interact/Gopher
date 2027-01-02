import java.io.*;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.*;
import java.util.*;

/** Java serialization of objects, records and enums. */
public class Serial {

    static class SerialBase implements Serializable {
        private static final long serialVersionUID = 1L;
        static int created;
        final String inherited;
        int counter;

        SerialBase(String inherited) {
            created++;
            this.inherited = inherited;
            this.counter = created;
        }
    }

    static class SerialDerived extends SerialBase {
        private static final long serialVersionUID = 2L;
        transient String cache = "not written";
        int own;
        Object other;

        SerialDerived(String inherited, int own) {
            super(inherited);
            this.own = own;
            this.other = Integer.valueOf(own * 3);
        }

        protected void writeObject(ObjectOutputStream out) throws IOException {
            out.defaultWriteObject();
            out.writeInt(counter * 100);
        }

        protected void readObject(ObjectInputStream in) throws IOException, ClassNotFoundException {
            in.defaultReadObject();
            counter = in.readInt() / 100;
        }
    }

    static class SerialSingleton implements Serializable {
        private static final long serialVersionUID = 1L;
        private static final SerialSingleton INSTANCE = new SerialSingleton("only");
        String value;

        private SerialSingleton(String value) {
            this.value = value;
        }

        static SerialSingleton instance() {
            return INSTANCE;
        }

        private Object writeReplace() {
            return new SerialHolder(value);
        }

        private Object readResolve() {
            return INSTANCE;
        }
    }

    static class SerialHolder implements Serializable {
        private static final long serialVersionUID = 1L;
        String value;

        SerialHolder(String value) {
            this.value = value;
        }

        private Object readResolve() {
            return SerialSingleton.instance();
        }
    }

    static class SerialExternal implements Externalizable {
        private static final long serialVersionUID = 1L;
        String text;
        int number;

        public SerialExternal() {
            text = "fresh";
            number = -1;
        }

        SerialExternal(String text, int number) {
            this.text = text;
            this.number = number;
        }

        @Override
        public void writeExternal(ObjectOutput out) throws IOException {
            out.writeUTF(text);
            out.writeInt(number);
        }

        @Override
        public void readExternal(ObjectInput in) throws IOException {
            text = in.readUTF();
            number = in.readInt();
        }
    }

    static class SerialBroken implements Serializable {
        private static final long serialVersionUID = 1L;
        Object payload = new ArrayList<>();

        protected void writeObject(ObjectOutputStream out) throws IOException {
            throw new IOException("write failed on purpose");
        }
    }

    static class SerialChecking implements Serializable {
        private static final long serialVersionUID = 1L;
        List<String> items;

        protected void readObject(ObjectInputStream in) throws IOException, ClassNotFoundException {
            in.defaultReadObject();
            if (items.size() > 2) throw new IOException("too many items");
        }
    }

    static class SerialCycle implements Serializable {
        private static final long serialVersionUID = 1L;
        String name;
        SerialCycle friend;

        SerialCycle(String name) {
            this.name = name;
        }
    }

    record SerialPoint(int x, int y) implements Serializable {
        SerialPoint {
            if (x < 0) x = 0;
            if (y > 100) y = 100;
        }

        SerialPoint(int value) {
            this(value, value);
        }
    }

    record SerialLine(String label, List<String> parts) implements Serializable {
        SerialLine {
            parts = List.copyOf(parts);
        }
    }

    record SerialValue(double number, int ignored) implements Serializable {
        SerialValue {
            if (Double.isNaN(number)) number = 0.0;
        }
    }

    enum SerialColour {
        RED(1), GREEN(2), BLUE(3);

        final int weight;

        SerialColour(int weight) {
            this.weight = weight;
        }

        int weight() {
            return weight;
        }
    }

    public static void main(String[] args) throws Exception {
        basics();
        custom();
        records();
        enums();
        cycles();
        failures();
        collections();
        streams();
    }

    static void collections() throws Exception {
        List<String> list = new ArrayList<>(List.of("b", "a", "c"));
        List<String> listBack = (List<String>) roundTrip((Object) list);
        System.out.println("list: " + listBack.size() + " " + listBack.get(0) + " " + (listBack == list));
        for (int i = 0; i < listBack.size(); i++) {
            System.out.println("list entry " + i + ": " + listBack.get(i) + " same " + (listBack.get(i) == list.get(i)));
        }
        Deque<String> deque = new ArrayDeque<>(List.of("one", "two"));
        System.out.println("deque: " + ((ArrayDeque<String>) roundTrip((Object) deque)).peekFirst());
        Map<String, Integer> map = new HashMap<>();
        map.put("b", 2);
        map.put("a", 1);
        Map<String, Integer> mapBack = (Map<String, Integer>) roundTrip((Object) map);
        List<String> keys = new ArrayList<>(mapBack.keySet());
        Collections.sort(keys);
        for (String key : keys) {
            System.out.println("map entry " + key + ": " + mapBack.get(key) + " shared " + (mapBack.get(key) == map.get(key)));
        }
        Set<SerialPoint> points = new LinkedHashSet<>(List.of(new SerialPoint(1, 2), new SerialPoint(3, 4)));
        System.out.println("set: " + ((LinkedHashSet<SerialPoint>) roundTrip((Object) points)).size() + " " + new LinkedHashSet<>(points).equals(new LinkedHashSet<>(List.of(new SerialPoint(1, 2), new SerialPoint(3, 4)))));
        System.out.println("empty list: " + ((List<?>) roundTrip((Object) new ArrayList<>())).size());
        System.out.println("null element list: " + ((List<?>) roundTrip((Object) Arrays.asList("a", null))));
        System.out.println("atomic: " + roundTrip(new java.util.concurrent.atomic.AtomicInteger(5)));
        System.out.println("nested lists: " + roundTrip(new ArrayList<>(List.of(new ArrayList<>(List.of(new ArrayList<>(List.of("deep"))))))));
        SerialPoint[] array = new SerialPoint[] {new SerialPoint(1, 1), null};
        System.out.println("array of records: " + Arrays.toString((SerialPoint[]) roundTrip(array)));
    }

    static byte[] bytesOf(Object value) throws IOException {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (ObjectOutputStream out = new ObjectOutputStream(bytes)) {
            out.writeObject(value);
        }
        return bytes.toByteArray();
    }

    static Object roundTrip(Object value) throws Exception {
        byte[] bytes = bytesOf(value);
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(bytes))) {
            return in.readObject();
        }
    }

    static void basics() throws Exception {
        System.out.println("empty: " + roundTrip(null));
        System.out.println("string: " + roundTrip("grüße"));
        System.out.println("integer: " + roundTrip(Integer.valueOf(-7)) + " " + roundTrip(Integer.MAX_VALUE));
        System.out.println("long: " + roundTrip(Long.MIN_VALUE));
        System.out.println("doubles: " + roundTrip(Double.valueOf(Double.NaN)) + " " + roundTrip(Double.valueOf(-0.0)) + " " + Double.doubleToRawLongBits((Double) roundTrip(Double.valueOf(-0.0))));
        System.out.println("floats: " + roundTrip(Float.valueOf(Float.MIN_VALUE)) + " " + roundTrip(Float.valueOf(1.0f / 0.0f)));
        System.out.println("char: " + ((Character) roundTrip('漢')).charValue() + " boolean: " + roundTrip(Boolean.FALSE));
        System.out.println("big: " + roundTrip(new BigInteger("123456789012345678901234567890")) + " " + roundTrip(new BigDecimal("1.10")));
        System.out.println("dates: " + roundTrip(LocalDate.of(2024, 2, 29)) + " " + roundTrip(LocalTime.of(13, 45, 6)) + " " + roundTrip(Duration.ofSeconds(90)));
        System.out.println("instant: " + roundTrip(Instant.ofEpochSecond(0)));
        System.out.println("uuid: " + roundTrip(UUID.nameUUIDFromBytes(new byte[] {1, 2, 3})));
        byte[] raw = new byte[] {0, (byte) 127, (byte) -128, (byte) -1};
        System.out.println("byte array: " + Arrays.toString((byte[]) roundTrip(raw)) + " " + Arrays.equals(raw, (byte[]) roundTrip(raw)));
        System.out.println("int array: " + Arrays.toString((int[]) roundTrip(new int[] {5, -6, 7})));
        System.out.println("object array: " + Arrays.deepToString((Object[]) roundTrip(new Object[] {"a", Integer.valueOf(2), null})));
        System.out.println("string array: " + Arrays.toString((String[]) roundTrip(new String[] {"x", null, "y"})));
        SerialDerived derived = new SerialDerived("base", 4);
        SerialDerived back = (SerialDerived) roundTrip(derived);
        System.out.println("inheritance: " + back.inherited + " " + back.counter + " " + back.own + " " + back.other);
        System.out.println("transient: " + back.cache + " " + (derived.cache == null));
        System.out.println("static field: " + SerialBase.created);
        System.out.println("same values: " + back.equals(derived) + " " + (back == derived));
        SerialBase plain = (SerialBase) roundTrip(new SerialBase("only base"));
        System.out.println("plain base: " + plain.inherited + " " + plain.counter);
        System.out.println("identity after round trip: " + (plain.inherited == derived.inherited));
        System.out.println("header: " + Integer.toHexString(bytesOf("x")[0] & 0xFF) + Integer.toHexString(bytesOf("x")[1] & 0xFF) + Integer.toHexString(bytesOf("x")[2] & 0xFF) + Integer.toHexString(bytesOf("x")[3] & 0xFF));
        SerialDerived withOther = new SerialDerived("base", 1);
        withOther.other = new SerialPoint(3, 4);
        SerialDerived otherBack = (SerialDerived) roundTrip(withOther);
        System.out.println("nested object: " + otherBack.other + " " + (otherBack.other == otherBack.other));
    }

    static void custom() throws Exception {
        SerialSingleton singleton = SerialSingleton.instance();
        SerialSingleton back = (SerialSingleton) roundTrip(singleton);
        System.out.println("singleton: " + back.value + " same " + (back == singleton));
        Object resolved = roundTrip(new SerialHolder("text"));
        System.out.println("holder resolves: " + resolved.getClass().getSimpleName() + " is singleton " + (((Object) resolved) == (Object) singleton));
        SerialExternal external = (SerialExternal) roundTrip(new SerialExternal("written", 7));
        System.out.println("external: " + external.text + " " + external.number);
        SerialExternal fresh = (SerialExternal) roundTrip(new SerialExternal("x", 1));
        System.out.println("external fields: " + fresh.text + " " + fresh.number + " same " + (fresh != external));
        SerialBroken broken = new SerialBroken();
        try {
            bytesOf(broken);
            System.out.println("custom write: written");
        } catch (IOException e) {
            System.out.println("custom write: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
        SerialChecking checking = new SerialChecking();
        checking.items = List.of("a", "b", "c");
        try {
            roundTrip(checking);
            System.out.println("custom read: accepted");
        } catch (IOException e) {
            System.out.println("custom read: " + e.getClass().getSimpleName() + " " + e.getMessage() + " cause " + (e.getCause() == null));
        }
        SerialChecking allowed = new SerialChecking();
        allowed.items = List.of("a", "b");
        System.out.println("custom read ok: " + ((SerialChecking) roundTrip(allowed)).items);
        SerialValue checked = new SerialValue(Double.NaN, 5);
        System.out.println("record field kept: " + roundTrip(checked));
        System.out.println("class names: " + roundTrip(new SerialHolder("n")).getClass().getSimpleName());
    }

    static void records() throws Exception {
        SerialPoint point = new SerialPoint(-5, 200);
        SerialPoint pointBack = (SerialPoint) roundTrip(point);
        System.out.println("record: " + pointBack + " equal " + pointBack.equals(point) + " " + point);
        SerialPoint single = new SerialPoint(7);
        SerialPoint singleBack = (SerialPoint) roundTrip(single);
        System.out.println("record secondary: " + singleBack + " " + single);
        SerialLine line = new SerialLine("line", new ArrayList<>(List.of("b", "a")));
        SerialLine lineBack = (SerialLine) roundTrip(line);
        System.out.println("record list: " + lineBack + " " + lineBack.parts().getClass().getSimpleName());
        try {
            roundTrip(new SerialLine("bad", null));
            System.out.println("record null list: accepted");
        } catch (Exception e) {
            System.out.println("record null list: " + e.getClass().getSimpleName());
        }
        SerialValue value = new SerialValue(-1.5, 3);
        System.out.println("record doubles: " + roundTrip(value) + " " + value);
        System.out.println("record toString: " + pointBack + " " + String.format(Locale.ROOT, "%d", pointBack.x()));
        System.out.println("record hash: " + (pointBack.hashCode() == point.hashCode()) + " " + pointBack.equals(new SerialPoint(0, 100)));
        Map<SerialPoint, String> keyed = new HashMap<>();
        keyed.put(point, "value");
        keyed.put(new SerialPoint(5, 5), "other");
        Map<SerialPoint, String> keyedBack = (Map<SerialPoint, String>) roundTrip((Object) keyed);
        System.out.println("record as key: " + keyedBack.size() + " " + keyedBack.get(point) + " " + keyedBack.get(new SerialPoint(5, 5)));
        record SerialInner(String text) implements Serializable {
        }
        SerialInner inner = new SerialInner("inner");
        System.out.println("local record: " + roundTrip(inner) + " " + inner.equals(roundTrip(inner)));
    }

    static void enums() throws Exception {
        SerialColour colour = (SerialColour) roundTrip(SerialColour.GREEN);
        System.out.println("enum: " + colour + " weight " + colour.weight() + " same " + (colour == SerialColour.GREEN));
        for (SerialColour value : SerialColour.values()) {
            SerialColour back = (SerialColour) roundTrip(value);
            System.out.println("enum value " + value + " ordinal " + back.ordinal() + " equal " + (back == value) + " " + back.name());
        }
        System.out.println("enum set: " + roundTrip(EnumSet.of(SerialColour.BLUE, SerialColour.RED)));
        EnumMap<SerialColour, Integer> map = new EnumMap<>(SerialColour.class);
        map.put(SerialColour.RED, 1);
        map.put(SerialColour.BLUE, 3);
        System.out.println("enum map: " + roundTrip(map) + " " + map.get(SerialColour.GREEN));
        System.out.println("enum in record: " + roundTrip(new SerialTag(SerialColour.BLUE)));
        System.out.println("enum valueOf: " + SerialColour.valueOf("RED") + " " + SerialColour.valueOf("RED").weight);
        System.out.println("enum compare: " + SerialColour.RED.compareTo(SerialColour.BLUE) + " " + EnumSet.allOf(SerialColour.class).size());
        System.out.println("enum ordinal of last: " + SerialColour.values()[2].ordinal());
        System.out.println("enum switch: " + describe(SerialColour.BLUE));
    }

    record SerialTag(SerialColour colour) implements Serializable {
    }

    static String describe(SerialColour colour) {
        return switch (colour) {
            case RED -> "warm";
            case GREEN -> "fresh";
            case BLUE -> "cold";
        };
    }

    static void cycles() throws Exception {
        SerialCycle first = new SerialCycle("first");
        SerialCycle second = new SerialCycle("second");
        first.friend = second;
        second.friend = first;
        SerialCycle cycleBack = (SerialCycle) roundTrip(first);
        System.out.println("cycle: " + cycleBack.name + " " + cycleBack.friend.name + " " + (cycleBack.friend.friend == cycleBack));
        SerialCycle self = new SerialCycle("self");
        self.friend = self;
        SerialCycle selfBack = (SerialCycle) roundTrip(self);
        System.out.println("self reference: " + selfBack.name + " " + (selfBack.friend == selfBack));
        SerialShared shared = new SerialShared();
        shared.left = new SerialCycle("shared");
        shared.right = shared.left;
        SerialShared sharedBack = (SerialShared) roundTrip(shared);
        System.out.println("shared reference: " + (sharedBack.left == sharedBack.right) + " " + sharedBack.left.name);
        SerialLink link = null;
        for (int i = 0; i < 200; i++) link = new SerialLink(i, link);
        SerialLink deep = (SerialLink) roundTrip(link);
        int depth = 0;
        for (SerialLink node = deep; node != null; node = node.next) depth++;
        System.out.println("deep chain: " + depth + " first " + deep.value + " last " + tail(deep));
        System.out.println("cycle inside record: " + roundTrip(new SerialLoop("loop")));
        SerialNode node = new SerialNode("root");
        node.children.add(new SerialNode("leaf"));
        node.children.add(new SerialNode("leaf"));
        SerialNode nodeBack = (SerialNode) roundTrip(node);
        System.out.println("tree: " + nodeBack.name + " children " + nodeBack.children.size() + " " + nodeBack.children);
        System.out.println("cycle length: " + bytesOf(first).length + " " + (bytesOf(first).length == bytesOf(first).length));
    }

    static int tail(SerialLink link) {
        SerialLink node = link;
        while (node.next != null) node = node.next;
        return node.value;
    }

    static class SerialShared implements Serializable {
        private static final long serialVersionUID = 1L;
        SerialCycle left;
        SerialCycle right;
    }

    static class SerialLink implements Serializable {
        private static final long serialVersionUID = 1L;
        final int value;
        final SerialLink next;

        SerialLink(int value, SerialLink next) {
            this.value = value;
            this.next = next;
        }
    }

    static class SerialLoop implements Serializable {
        private static final long serialVersionUID = 1L;
        final String name;
        final List<Object> parts = new ArrayList<>();

        SerialLoop(String name) {
            this.name = name;
            parts.add(name);
            parts.add(parts);
        }
    }

    static class SerialNode implements Serializable {
        private static final long serialVersionUID = 1L;
        final String name;
        final List<SerialNode> children = new ArrayList<>();

        SerialNode(String name) {
            this.name = name;
        }
    }

    static void failures() throws Exception {
        try {
            bytesOf(new SerialUnserializable());
            System.out.println("member: written");
        } catch (NotSerializableException e) {
            System.out.println("member: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
        try {
            bytesOf(new SerialPlain());
            System.out.println("plain class: written");
        } catch (NotSerializableException e) {
            System.out.println("plain class: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
        SerialFailure cause = new SerialFailure("cause");
        cause.initCause(new IllegalArgumentException("root"));
        cause.addSuppressed(new ArithmeticException("/ by zero"));
        SerialFailure failure = (SerialFailure) roundTrip(cause);
        System.out.println("throwable: " + failure.getClass().getSimpleName() + " " + failure.getMessage() + " " + failure.getCause().getMessage());
        System.out.println("throwable suppressed: " + failure.getSuppressed().length + " " + failure.getSuppressed()[0].getClass().getSimpleName());
        System.out.println("throwable stack: " + (failure.getStackTrace().length > 0) + " root " + failure.getCause().getClass().getSimpleName() + " " + (failure.getCause().getCause() == null));
        try {
            roundTrip(new Object());
            System.out.println("read of plain: accepted");
        } catch (Exception e) {
            System.out.println("read of plain: " + e.getClass().getSimpleName());
        }
        try {
            byte[] bytes = bytesOf("stream");
            bytes[bytes.length - 1] ^= 0xFF;
            roundTripBytes(bytes);
            System.out.println("corrupt: accepted");
        } catch (Exception e) {
            System.out.println("corrupt: " + e.getClass().getSimpleName());
        }
        try {
            Object point = roundTrip("a string");
            SerialPoint wrong = (SerialPoint) point;
            System.out.println("wrong type: " + wrong);
        } catch (Exception e) {
            System.out.println("wrong type: " + e.getClass().getSimpleName());
        }
    }

    static Object roundTripBytes(byte[] bytes) throws Exception {
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(bytes))) {
            return in.readObject();
        }
    }

    static class SerialUnserializable implements Serializable {
        private static final long serialVersionUID = 1L;
        Object member = Thread.currentThread();
    }

    static class SerialPlain {
        String text = "not serializable";
    }

    static class SerialFailure extends RuntimeException {
        private static final long serialVersionUID = 1L;

        SerialFailure(String message) {
            super(message);
        }
    }

    static void streams() throws Exception {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (ObjectOutputStream out = new ObjectOutputStream(bytes)) {
            out.writeInt(7);
            out.writeLong(-9);
            out.writeUTF("text");
            out.writeBoolean(true);
            out.writeDouble(1.5);
            out.writeObject("shared");
            out.writeObject("shared");
            out.flush();
            System.out.println("stream bytes: " + bytes.size());
        }
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(bytes.toByteArray()))) {
            System.out.println("stream read: " + in.readInt() + " " + in.readLong() + " " + in.readUTF() + " " + in.readBoolean() + " " + in.readDouble());
            Object first = in.readObject();
            Object second = in.readObject();
            System.out.println("stream shared: " + first + " " + (first == second));
            System.out.println("available: " + in.available());
        }
        ByteArrayOutputStream reset = new ByteArrayOutputStream();
        try (ObjectOutputStream out = new ObjectOutputStream(reset)) {
            out.writeObject(new SerialCycle("before reset"));
            out.reset();
            out.writeObject("after reset");
        }
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(reset.toByteArray()))) {
            System.out.println("after reset: " + in.readObject() + " " + in.readObject());
        }
        ByteArrayOutputStream unshared = new ByteArrayOutputStream();
        try (ObjectOutputStream out = new ObjectOutputStream(unshared)) {
            SerialPoint point = new SerialPoint(1, 2);
            out.writeObject(point);
            out.writeUnshared(point);
        }
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(unshared.toByteArray()))) {
            Object first = in.readObject();
            Object second = in.readObject();
            System.out.println("unshared: " + first + " " + (first == second));
        }
        try (ObjectOutputStream out = new ObjectOutputStream(new ByteArrayOutputStream())) {
            out.close();
            out.writeObject("closed");
            System.out.println("write after close: accepted");
        } catch (IOException e) {
            System.out.println("write after close: " + e.getClass().getSimpleName());
        }
        try (ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(new byte[] {1, 2, 3, 4}))) {
            in.readObject();
            System.out.println("bad header: accepted");
        } catch (IOException e) {
            System.out.println("bad header: " + e.getClass().getSimpleName() + " " + (e.getMessage() != null));
        }
        java.io.ObjectStreamClass descriptor = java.io.ObjectStreamClass.lookup(SerialPoint.class);
        System.out.println("descriptor: " + descriptor.getName() + " version " + descriptor.getSerialVersionUID() + " same lookup " + (descriptor == java.io.ObjectStreamClass.lookup(SerialPoint.class)));
    }
}