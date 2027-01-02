// Permissions with groups, weights, wildcards, contexts and temporary
// nodes, with a cache that is invalidated when something changes.
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.EnumMap;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;

public class SrvPermissions {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void f(String label, double value) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%.4f", value));
    }

    // ---------------------------------------------------------------- nodes

    /** A permission node: a name made of dots plus an optional value and an expire time. */
    static final class SrvPermissionsNode {
        final String name;
        final Object value;
        final long expiresAt;

        SrvPermissionsNode(String name, Object value, long expiresAt) {
            this.name = name;
            this.value = value;
            this.expiresAt = expiresAt;
        }

        static SrvPermissionsNode of(String name) {
            return new SrvPermissionsNode(name, Boolean.TRUE, Long.MIN_VALUE);
        }

        boolean wildcard() {
            return name.equals("*");
        }

        boolean temporary() {
            return expiresAt != Long.MIN_VALUE;
        }

        int compareName(SrvPermissionsNode other) {
            return compare(this.name, other.name);
        }

        int depth() {
            int n = 1;
            for (int i = 0; i < name.length(); i++) {
                if (name.charAt(i) == '.') {
                    n++;
                }
            }
            return n;
        }

        int compareTo(SrvPermissionsNode other) {
            int byName = compareName(other);
            if (byName != 0) {
                return byName;
            }
            int byValue = compareValue(this, other);
            return byValue != 0 ? byValue : Long.compare(expiresAt, other.expiresAt);
        }

        // Node names are compared label by label, so that "a.b" sorts before
        // "a.b.c" and an uppercase label does not sort before a lowercase one.
        static int compare(String a, String b) {
            int pa = 0;
            int pb = 0;
            while (true) {
                boolean aDone = pa >= a.length();
                boolean bDone = pb >= b.length();
                if (aDone && bDone) {
                    return 0;
                }
                if (aDone) {
                    return -1;
                }
                if (bDone) {
                    return 1;
                }
                int ea = a.indexOf('.', pa);
                int eb = b.indexOf('.', pb);
                ea = ea < 0 ? a.length() : ea;
                eb = eb < 0 ? b.length() : eb;
                int diff = a.substring(pa, ea).compareTo(b.substring(pb, eb));
                if (diff != 0) {
                    return diff;
                }
                pa = ea + 1;
                pb = eb + 1;
            }
        }

        static int compareValue(SrvPermissionsNode a, SrvPermissionsNode b) {
            return compareValue(a.value, b.value);
        }

        @SuppressWarnings("unchecked")
        static int compareValue(Object a, Object b) {
            if (a instanceof Boolean && b instanceof Boolean) {
                return Boolean.compare((Boolean) a, (Boolean) b);
            }
            if (a instanceof Number && b instanceof Number) {
                return Double.compare(((Number) a).doubleValue(), ((Number) b).doubleValue());
            }
            if (a instanceof String && b instanceof String) {
                return ((String) a).compareTo((String) b);
            }
            if (a == null) {
                return b == null ? 0 : -1;
            }
            if (b == null) {
                return 1;
            }
            return ((Comparable<Object>) a).compareTo(b);
        }

        static int compare(SrvPermissionsNode a, SrvPermissionsNode b) {
            return a.compareTo(b);
        }

        String describe() {
            return name + (value == Boolean.TRUE ? "" : "=" + value)
                    + (temporary() ? "@" + expiresAt : "");
        }
    }

    // ---------------------------------------------------------- attachments

    /** Where a holder sits, which decides whether a cached result may be reused. */
    enum SrvPermissionsScope {
        GLOBAL,
        WORLD,
        SERVER
    }

    static final class SrvPermissionsAttachment {
        final SrvPermissionsScope scope;
        final String key;
        final SrvPermissionsNode node;
        final long expiresAt;
        final long weight;
        final SrvPermissionsHolder owner;

        SrvPermissionsAttachment(SrvPermissionsScope scope, String key, SrvPermissionsNode node, long expiresAt,
                long weight, SrvPermissionsHolder owner) {
            this.scope = scope;
            this.key = key;
            this.node = node;
            this.expiresAt = expiresAt;
            this.weight = weight;
            this.owner = owner;
        }

        String describe() {
            return scope + ":" + key + ":" + node.describe();
        }

        @Override
        public String toString() {
            return describe();
        }
    }

    /** A permission holder: a user or a group, with a weight and parents. */
    static final class SrvPermissionsHolder {
        final String name;
        final long weight;
        final List<SrvPermissionsHolder> parents = new ArrayList<>();
        final List<SrvPermissionsAttachment> children = new ArrayList<>();
        final Map<SrvPermissionsScope, Map<String, List<SrvPermissionsAttachment>>> byContext =
                new EnumMap<>(SrvPermissionsScope.class);
        final List<String> prefixes = new ArrayList<>();
        int depth;

        SrvPermissionsHolder(String name, long weight) {
            this.name = name;
            this.weight = weight;
        }

        void addParent(SrvPermissionsHolder p) {
            parents.add(p);
            depth = Math.max(p.depth + 1, depth);
            parents.sort(Comparator.comparingLong((SrvPermissionsHolder h) -> -h.weight)
                    .thenComparing(h -> h.name));
        }

        void attach(SrvPermissionsAttachment a) {
            children.add(a);
            byContext.computeIfAbsent(a.scope, k -> new TreeMap<>())
                    .computeIfAbsent(a.key, k -> new ArrayList<>())
                    .add(a);
        }

        void addPrefix(String prefix) {
            prefixes.add(prefix);
            Collections.sort(prefixes, Collections.reverseOrder());
        }

        boolean hasChild(SrvPermissionsNode node) {
            return children.contains(node);
        }

        List<SrvPermissionsAttachment> scoped(SrvPermissionsScope scope) {
            Map<String, List<SrvPermissionsAttachment>> row = byContext.get(scope);
            if (row == null) {
                return List.of();
            }
            List<SrvPermissionsAttachment> out = new ArrayList<>();
            for (List<SrvPermissionsAttachment> list : row.values()) {
                out.addAll(list);
            }
            return out;
        }

        int attachmentCount() {
            return children.size();
        }

        String describe() {
            return name + "#" + weight + "(" + attachmentCount() + ")";
        }

        @Override
        public String toString() {
            return name;
        }
    }

    /** The permission manager: a clock, an inheritance graph and a cache. */
    static final class SrvPermissionsManager {
        final Map<String, SrvPermissionsHolder> holders = new TreeMap<>();
        final SrvPermissionsHolder defaults;
        long now;
        int cacheHits;
        int cacheMisses;
        int invalidations;
        // The cache is keyed by holder identity so that two holders with the
        // same name never share an entry.
        Map<SrvPermissionsHolder, Map<String, Boolean>> cache = new IdentityHashMap<>();

        SrvPermissionsManager() {
            defaults = new SrvPermissionsHolder("*", 0L);
            holders.put("*", defaults);
        }

        SrvPermissionsHolder holder(String name, long weight) {
            SrvPermissionsHolder h = holders.get(name);
            if (h == null) {
                h = new SrvPermissionsHolder(name, weight);
                holders.put(name, h);
            }
            return h;
        }

        SrvPermissionsHolder get(String name) {
            return holders.get(name);
        }

        SrvPermissionsAttachment attach(SrvPermissionsHolder who, SrvPermissionsScope scope, String key,
                SrvPermissionsNode node, long expiresAt) {
            SrvPermissionsAttachment a =
                    new SrvPermissionsAttachment(scope, key, node, expiresAt, who.weight, who);
            who.attach(a);
            return a;
        }

        SrvPermissionsAttachment attach(SrvPermissionsHolder who, SrvPermissionsScope scope, String key,
                String node) {
            return attach(who, scope, key, SrvPermissionsNode.of(node), Long.MIN_VALUE);
        }

        // A node with a value: the expiry comes from the node itself.
        SrvPermissionsAttachment attach(SrvPermissionsHolder who, SrvPermissionsScope scope, String key,
                SrvPermissionsNode node) {
            return attach(who, scope, key, node, node.expiresAt);
        }

        // The prefix that comes from a meta node such as prefix.10 or the
        // longest one that covers the node asked for.
        List<String> prefixesFor(SrvPermissionsHolder who, SrvPermissionsScope scope, String key, String node) {
            List<String> out = new ArrayList<>();
            for (SrvPermissionsHolder h : chain(who)) {
                for (SrvPermissionsAttachment a : h.scoped(scope)) {
                    if (!a.node.name.startsWith("prefix.") || !covers(a.node, node)) {
                        continue;
                    }
                    if (!a.key.isEmpty() && !a.key.equals(key)) {
                        continue;
                    }
                    if (a.node.value instanceof String text) {
                        out.add(h.name + ":" + text);
                    }
                }
            }
            out.sort(Collections.reverseOrder());
            return out;
        }

        void advance(long millis) {
            now += millis;
        }

        void invalidate(SrvPermissionsHolder who) {
            cache.remove(who);
            invalidations++;
        }

        void invalidateAll() {
            cache.clear();
            invalidations++;
        }

        boolean cached(SrvPermissionsHolder who, SrvPermissionsScope scope, String key, String node) {
            Map<String, Boolean> row = cache.get(who);
            return row != null && row.containsKey(scope + "/" + key + "/" + node);
        }

        int cachedSize() {
            return cache.size();
        }

        int cachedKeys(SrvPermissionsHolder who) {
            Map<String, Boolean> row = cache.get(who);
            return row == null ? 0 : row.size();
        }

        // The result of one lookup: the attachment that wins or that nothing matched.
        static final class SrvPermissionsHit {
            final SrvPermissionsNode node;
            final boolean decision;
            final String via;

            SrvPermissionsHit(SrvPermissionsNode node, boolean decision, String via) {
                this.node = node;
                this.decision = decision;
                this.via = via;
            }

            String describe() {
                return (decision ? "+" : "-") + node.describe() + " via " + via;
            }
        }

        SrvPermissionsHit lookup(SrvPermissionsHolder who, SrvPermissionsScope scope, String key, String node) {
            String cacheKey = scope + "/" + key + "/" + node;
            Map<String, Boolean> row = cache.computeIfAbsent(who, k -> new TreeMap<>());
            Boolean hit = row.get(cacheKey);
            if (hit != null) {
                cacheHits++;
                return new SrvPermissionsHit(SrvPermissionsNode.of(node), hit, "cache");
            }
            cacheMisses++;
            SrvPermissionsHit live = walk(who, scope, key, node);
            if (!expired(chain(who), scope, key, node)) {
                row.put(cacheKey, live.decision);
            }
            return live;
        }

        // A lookup that touches an attachment with an end time is not cached:
        // after the clock moves on the same lookup has to give the other answer.
        private boolean expired(List<SrvPermissionsHolder> holders, SrvPermissionsScope scope, String key,
                String node) {
            for (SrvPermissionsHolder h : holders) {
                for (SrvPermissionsAttachment a : candidates(h, scope, key, node)) {
                    if (a.expiresAt != Long.MIN_VALUE) {
                        return true;
                    }
                }
            }
            return false;
        }

        static List<SrvPermissionsAttachment> list(SrvPermissionsHolder h, SrvPermissionsScope scope, String key,
                String node) {
            Map<String, List<SrvPermissionsAttachment>> row = h.byContext.get(scope);
            if (row == null) {
                return List.of();
            }
            List<SrvPermissionsAttachment> exact = row.get(key);
            return exact == null ? List.of() : matching(exact, node);
        }

        static List<SrvPermissionsAttachment> matching(List<SrvPermissionsAttachment> list, String node) {
            List<SrvPermissionsAttachment> out = new ArrayList<>();
            for (SrvPermissionsAttachment a : list) {
                if (covers(a.node, node)) {
                    out.add(a);
                }
            }
            return out;
        }

        static boolean covers(SrvPermissionsNode pattern, String node) {
            if (pattern.name.equals(node) || pattern.wildcard()) {
                return true;
            }
            if (!pattern.name.endsWith(".*")) {
                return false;
            }
            String prefix = pattern.name.substring(0, pattern.name.length() - 2);
            return node.equals(prefix) || node.startsWith(prefix + ".");
        }

        // Every holder that can attach the node: the holder itself first, then
        // the parents depth by depth. A holder that is already listed is skipped,
        // because a graph that has a cycle must still terminate.
        static List<SrvPermissionsHolder> chain(SrvPermissionsHolder who) {
            List<SrvPermissionsHolder> out = new ArrayList<>();
            List<SrvPermissionsHolder> level = new ArrayList<>();
            level.add(who);
            while (!level.isEmpty()) {
                List<SrvPermissionsHolder> next = new ArrayList<>();
                for (SrvPermissionsHolder h : level) {
                    if (out.contains(h)) {
                        continue;
                    }
                    out.add(h);
                    next.addAll(h.parents);
                }
                level = next;
            }
            return out;
        }

        // An attachment together with the holder it came from, so that a holder
        // that inherits the same node twice can still be told apart.
        record SrvPermissionsCandidate(SrvPermissionsAttachment a, SrvPermissionsHolder holder, int index)
                implements Comparable<SrvPermissionsCandidate> {

            @Override
            public int compareTo(SrvPermissionsCandidate other) {
                int byRule = SrvPermissionsManager.compare(a, other.a);
                // Two equal candidates keep the order in which they were found,
                // which is the order of the inheritance chain.
                return byRule != 0 ? byRule : Integer.compare(index, other.index);
            }
        }

        // The heavier weight wins, then a grant over a denial, then the more
        // specific node, then the longer lasting attachment.
        static int compare(SrvPermissionsAttachment a, SrvPermissionsAttachment b) {
            if (a.weight != b.weight) {
                return Long.compare(b.weight, a.weight);
            }
            if (a.node.value != b.node.value) {
                return Boolean.TRUE.equals(a.node.value) ? -1 : 1;
            }
            int specific = b.node.depth() - a.node.depth();
            if (specific != 0) {
                return specific;
            }
            if (!a.node.name.equals(b.node.name)) {
                return SrvPermissionsNode.compare(a.node.name, b.node.name);
            }
            return Long.compare(a.expiresAt, b.expiresAt);
        }


        private SrvPermissionsHit walk(SrvPermissionsHolder who, SrvPermissionsScope scope, String key, String node) {
            List<SrvPermissionsCandidate> found = new ArrayList<>();
            int index = 0;
            for (SrvPermissionsHolder h : chain(who)) {
                for (SrvPermissionsAttachment a : candidates(h, scope, key, node)) {
                    found.add(new SrvPermissionsCandidate(a, h, index++));
                }
            }
            Collections.sort(found);
            String via = "default";
            boolean decision = false;
            SrvPermissionsNode decided = SrvPermissionsNode.of(node);
            if (!found.isEmpty()) {
                SrvPermissionsCandidate winner = found.get(0);
                via = winner.holder.name + ":" + winner.a.scope + ":" + winner.a.key;
                decision = Boolean.TRUE.equals(winner.a.node.value);
                decided = winner.a.node;
            }
            return new SrvPermissionsHit(decided, decision, via);
        }

        private List<SrvPermissionsAttachment> candidates(SrvPermissionsHolder who, SrvPermissionsScope scope,
                String key, String node) {
            List<SrvPermissionsAttachment> out = new ArrayList<>();
            if (scope == SrvPermissionsScope.GLOBAL) {
                return matching(who.children, node);
            }
            out.addAll(list(who, scope, key, node));
            if (!key.isEmpty()) {
                out.addAll(list(who, scope, "", node));
            }
            return out;
        }
    }

    // ------------------------------------------------------------- scenarios

    static SrvPermissionsManager build() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder admin = m.holder("group.admin", 100L);
        SrvPermissionsHolder mod = m.holder("group.mod", 50L);
        SrvPermissionsHolder vip = m.holder("group.vip", 20L);
        SrvPermissionsHolder player = m.holder("group.player", 10L);
        SrvPermissionsHolder guest = m.holder("group.guest", 1L);
        m.attach(admin, SrvPermissionsScope.GLOBAL, "", "*");
        m.attach(mod, SrvPermissionsScope.GLOBAL, "", "srv.*");
        m.attach(mod, SrvPermissionsScope.GLOBAL, "", "srv.teleport");
        m.attach(vip, SrvPermissionsScope.GLOBAL, "", "srv.fly");
        m.attach(vip, SrvPermissionsScope.GLOBAL, "", "srv.chat.color");
        m.attach(player, SrvPermissionsScope.GLOBAL, "", "srv.chat");
        m.attach(player, SrvPermissionsScope.GLOBAL, "", "srv.break.*");
        m.attach(player, SrvPermissionsScope.WORLD, "plot",
                new SrvPermissionsNode("srv.break.bedrock", Boolean.FALSE, Long.MIN_VALUE));
        m.attach(player, SrvPermissionsScope.WORLD, "plot", "srv.break.stone");
        m.attach(guest, SrvPermissionsScope.GLOBAL, "", "srv.chat");
        m.attach(guest, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.build", Boolean.FALSE, Long.MIN_VALUE));
        return m;
    }

    static void lookups() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder alice = m.holder("alice", 10L);
        alice.addParent(m.get("group.player"));
        alice.addParent(m.get("group.mod"));
        s("look.aliceFly", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.fly").describe());
        s("look.aliceChat", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.chat").describe());
        s("look.aliceBreakStone", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.break.stone").describe());
        s("look.aliceBreakBedrock", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.break.bedrock").describe());
        s("look.aliceUnknown", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.unknown").describe());
        s("look.aliceRoot", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv").describe());
        s("look.hits", m.cacheHits);
        s("look.misses", m.cacheMisses);
        s("look.cached", m.cached(alice, SrvPermissionsScope.GLOBAL, "", "srv.fly"));
        s("look.cachedKeys", m.cachedKeys(alice));
        s("look.againCached", m.lookup(alice, SrvPermissionsScope.GLOBAL, "", "srv.fly").describe());
        s("look.hits2", m.cacheHits);
        s("look.misses2", m.cacheMisses);
    }

    static void inheritance() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder bob = m.holder("bob", 10L);
        bob.addParent(m.get("group.player"));
        s("inherit.player", bob.describe());
        s("inherit.buildGranted", m.lookup(bob, SrvPermissionsScope.GLOBAL, "", "srv.build").describe());
        SrvPermissionsHolder guest = m.get("group.guest");
        s("inherit.guestBuild", m.lookup(guest, SrvPermissionsScope.GLOBAL, "", "srv.build").describe());
        s("inherit.guestChat", m.lookup(guest, SrvPermissionsScope.GLOBAL, "", "srv.chat").describe());
        s("inherit.guestFly", m.lookup(guest, SrvPermissionsScope.GLOBAL, "", "srv.fly").describe());
        SrvPermissionsHolder owner = m.holder("owner", 100L);
        owner.addParent(m.get("group.admin"));
        owner.addParent(guest);
        s("inherit.ownerBuild", m.lookup(owner, SrvPermissionsScope.GLOBAL, "", "srv.build").describe());
        s("inherit.ownerChain", SrvPermissionsManager.chain(owner).size());
        s("inherit.ownerNames", chainNames(owner));
        s("inherit.cycleChain", SrvPermissionsManager.chain(cyclic()).size());
    }

    static List<String> chainNames(SrvPermissionsHolder h) {
        List<String> names = new ArrayList<>();
        for (SrvPermissionsHolder c : SrvPermissionsManager.chain(h)) {
            names.add(c.name);
        }
        return names;
    }

    static SrvPermissionsHolder cyclic() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder a = m.holder("a", 5L);
        SrvPermissionsHolder b = m.holder("b", 7L);
        a.addParent(b);
        b.addParent(a);
        a.addParent(a);
        return a;
    }

    static void weights() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder low = m.holder("low", 1L);
        SrvPermissionsHolder high = m.holder("high", 10L);
        m.attach(low, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.x", Boolean.TRUE, Long.MIN_VALUE));
        m.attach(high, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.x", Boolean.FALSE, Long.MIN_VALUE));
        SrvPermissionsHolder both = m.holder("both", 10L);
        both.addParent(low);
        both.addParent(high);
        s("weight.grantWins", m.lookup(both, SrvPermissionsScope.GLOBAL, "", "srv.x").describe());
        s("weight.hits", m.cacheHits);
        s("weight.misses", m.cacheMisses);
        SrvPermissionsHolder onlyLow = m.holder("onlyLow", 1L);
        onlyLow.addParent(low);
        s("weight.negated", m.lookup(onlyLow, SrvPermissionsScope.GLOBAL, "", "srv.x").describe());
        SrvPermissionsHolder heavyDeny = m.holder("heavyDeny", 100L);
        m.attach(heavyDeny, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.y", Boolean.FALSE, Long.MIN_VALUE));
        SrvPermissionsHolder mix = m.holder("mix", 1L);
        mix.addParent(heavyDeny);
        m.attach(mix, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.y", Boolean.TRUE, Long.MIN_VALUE));
        s("weight.heavierDeny", m.lookup(mix, SrvPermissionsScope.GLOBAL, "", "srv.y").describe());
    }

    static void contexts() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder carol = m.holder("carol", 10L);
        carol.addParent(m.get("group.player"));
        s("ctx.worldPlot", m.lookup(carol, SrvPermissionsScope.WORLD, "plot", "srv.break.bedrock").describe());
        s("ctx.worldSpawn", m.lookup(carol, SrvPermissionsScope.WORLD, "spawn", "srv.break.bedrock").describe());
        s("ctx.worldStone", m.lookup(carol, SrvPermissionsScope.WORLD, "plot", "srv.break.stone").describe());
        s("ctx.serverDefault", m.lookup(carol, SrvPermissionsScope.SERVER, "main", "srv.chat").describe());
        s("ctx.hits", m.cacheHits);
        s("ctx.misses", m.cacheMisses);
        s("ctx.cachedPlot", m.cached(carol, SrvPermissionsScope.WORLD, "plot", "srv.break.bedrock"));
        s("ctx.cachedSpawn", m.cached(carol, SrvPermissionsScope.WORLD, "spawn", "srv.break.bedrock"));
    }

    static void wildcards() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder h = m.holder("star", 1L);
        m.attach(h, SrvPermissionsScope.GLOBAL, "", "*");
        s("wild.everything", m.lookup(h, SrvPermissionsScope.GLOBAL, "", "anything.at.all").describe());
        s("wild.root", m.lookup(h, SrvPermissionsScope.GLOBAL, "", "").describe());
        SrvPermissionsHolder sub = m.holder("sub", 1L);
        m.attach(sub, SrvPermissionsScope.GLOBAL, "", "srv.*");
        s("wild.oneLabel", m.lookup(sub, SrvPermissionsScope.GLOBAL, "", "srv.a").describe());
        s("wild.twoLabels", m.lookup(sub, SrvPermissionsScope.GLOBAL, "", "srv.a.b").describe());
        s("wild.parentName", m.lookup(sub, SrvPermissionsScope.GLOBAL, "", "srv").describe());
        s("wild.other", m.lookup(sub, SrvPermissionsScope.GLOBAL, "", "other.a").describe());
        s("wild.emptyNode", m.lookup(sub, SrvPermissionsScope.GLOBAL, "", "").describe());
    }

    static void temporary() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder dave = m.holder("dave", 10L);
        dave.addParent(m.get("group.player"));
        m.attach(dave, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.temp", Boolean.TRUE, Long.MIN_VALUE + 5000L),
                Long.MIN_VALUE + 5000L);
        s("temp.before", m.lookup(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp").describe());
        s("temp.cached", m.cached(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp"));
        m.advance(4999L);
        s("temp.justBefore", m.lookup(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp").describe());
        m.advance(1L);
        s("temp.clock", m.now);
        s("temp.atEnd", m.lookup(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp").describe());
        m.advance(Long.MAX_VALUE / 2);
        s("temp.farFuture", m.lookup(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp").describe());
        m.advance(1L);
        s("temp.overflow", m.now);
        s("temp.hits", m.cacheHits);
        s("temp.misses", m.cacheMisses);
        s("temp.longEnd", m.lookup(dave, SrvPermissionsScope.GLOBAL, "", "srv.temp").describe());
    }

    static void invalidation() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder erin = m.holder("erin", 10L);
        erin.addParent(m.get("group.vip"));
        s("inv.first", m.lookup(erin, SrvPermissionsScope.GLOBAL, "", "srv.fly").describe());
        s("inv.cachedFirst", m.cached(erin, SrvPermissionsScope.GLOBAL, "", "srv.fly"));
        m.get("group.vip").addParent(m.get("group.admin"));
        s("inv.beforeInvalidate", m.lookup(erin, SrvPermissionsScope.GLOBAL, "", "srv").describe());
        s("inv.invalidations", m.invalidations);
        m.invalidate(erin);
        s("inv.cachedAfter", m.cached(erin, SrvPermissionsScope.GLOBAL, "", "srv.fly"));
        s("inv.cachedSize", m.cachedSize());
        s("inv.afterInvalidate", m.lookup(erin, SrvPermissionsScope.GLOBAL, "", "srv.fly").describe());
        m.invalidateAll();
        s("inv.clearedSize", m.cachedSize());
        s("inv.invalidations2", m.invalidations);
    }

    static void prefixes() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder vip = m.get("group.vip");
        SrvPermissionsNode prefix = new SrvPermissionsNode("prefix.10", "VIP ", Long.MIN_VALUE);
        m.attach(vip, SrvPermissionsScope.GLOBAL, "", prefix);
        SrvPermissionsHolder frank = m.holder("frank", 10L);
        frank.addParent(vip);
        s("prefix.values", m.prefixesFor(frank, SrvPermissionsScope.GLOBAL, "", "srv.chat"));
        s("prefix.none", m.prefixesFor(frank, SrvPermissionsScope.GLOBAL, "", "srv.other"));
        SrvPermissionsHolder mod = m.get("group.mod");
        m.attach(mod, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("prefix.20", "MOD ", Long.MIN_VALUE));
        SrvPermissionsHolder both = m.holder("both", 10L);
        both.addParent(mod);
        both.addParent(vip);
        s("prefix.two", m.prefixesFor(both, SrvPermissionsScope.GLOBAL, "", "srv.chat"));
        s("prefix.render", render(frank, m));
    }

    static String render(SrvPermissionsHolder h, SrvPermissionsManager m) {
        List<String> values = m.prefixesFor(h, SrvPermissionsScope.GLOBAL, "", "srv.chat");
        return values.isEmpty() ? "(plain)" : values.get(0) + h.name;
    }

    static void nodeOrder() {
        s("order.a", SrvPermissionsNode.compare("a.b", "a.b.c"));
        s("order.b", SrvPermissionsNode.compare("a.b.c", "a.b"));
        s("order.c", SrvPermissionsNode.compare("a.b", "a.b"));
        s("order.d", SrvPermissionsNode.compare("A.b", "a.b"));
        s("order.e", SrvPermissionsNode.compare("a", "a.b"));
        s("order.f", SrvPermissionsNode.compare("a.", "a"));
        s("order.g", SrvPermissionsNode.compare("a..b", "a.b"));
        s("order.h", SrvPermissionsNode.compare("", "a"));
        s("order.i", SrvPermissionsNode.compare("a.b.c", "a.b.d"));
        s("order.j", SrvPermissionsNode.compareValue(Boolean.FALSE, Boolean.TRUE));
        s("order.k", SrvPermissionsNode.compareValue(2, 10));
        s("order.l", SrvPermissionsNode.compareValue(null, "x"));
        List<SrvPermissionsNode> sorted = new ArrayList<>(List.of(
                SrvPermissionsNode.of("srv.z"), SrvPermissionsNode.of("srv.a.b"),
                SrvPermissionsNode.of("srv.A"), SrvPermissionsNode.of("srv.a")));
        sorted.sort(SrvPermissionsNode::compareTo);
        s("order.sorted", names(sorted));
    }

    static List<String> names(List<SrvPermissionsNode> nodes) {
        List<String> out = new ArrayList<>();
        for (SrvPermissionsNode n : nodes) {
            out.add(n.name);
        }
        return out;
    }

    static void attachmentOrder() {
        List<SrvPermissionsAttachment> list = new ArrayList<>();
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder h = m.holder("h", 1L);
        list.add(m.attach(h, SrvPermissionsScope.GLOBAL, "", "a"));
        list.add(m.attach(h, SrvPermissionsScope.GLOBAL, "", "*"));
        list.add(m.attach(h, SrvPermissionsScope.GLOBAL, "", "a.b"));
        Collections.sort(list, SrvPermissionsManager::compare);
        s("attach.sorted", names2(list));
        s("attach.coversStar", SrvPermissionsManager.covers(SrvPermissionsNode.of("*"), "x.y"));
        s("attach.coversPrefix", SrvPermissionsManager.covers(SrvPermissionsNode.of("a.*"), "a.b.c"));
        s("attach.coversNone", SrvPermissionsManager.covers(SrvPermissionsNode.of("a.*"), "b"));
    }

    static List<String> names2(List<SrvPermissionsAttachment> list) {
        List<String> out = new ArrayList<>();
        for (SrvPermissionsAttachment a : list) {
            out.add(a.node.name);
        }
        return out;
    }

    static void ticks() {
        SrvPermissionsManager m = build();
        SrvPermissionsHolder hank = m.holder("hank", 10L);
        hank.addParent(m.get("group.player"));
        m.attach(hank, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.vip", Boolean.TRUE, Long.MIN_VALUE + 20000L),
                Long.MIN_VALUE + 20000L);
        int allowed = 0;
        for (int tick = 0; tick < 400; tick++) {
            m.advance(100L);
            if (m.lookup(hank, SrvPermissionsScope.GLOBAL, "", "srv.vip").decision) {
                allowed++;
            }
        }
        s("tick.allowed", allowed);
        s("tick.clock", m.now);
        s("tick.hits", m.cacheHits);
        s("tick.misses", m.cacheMisses);
        s("tick.cachedSize", m.cachedSize());
        s("tick.afterExpiry", m.lookup(hank, SrvPermissionsScope.GLOBAL, "", "srv.vip").describe());
    }

    static void values() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder h = m.holder("values", 5L);
        m.attach(h, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.limit", 12.5, Long.MIN_VALUE));
        m.attach(h, SrvPermissionsScope.WORLD, "nether",
                new SrvPermissionsNode("srv.limit", 3.0, Long.MIN_VALUE));
        SrvPermissionsManager.SrvPermissionsHit global =
                m.lookup(h, SrvPermissionsScope.GLOBAL, "", "srv.limit");
        SrvPermissionsManager.SrvPermissionsHit nether =
                m.lookup(h, SrvPermissionsScope.WORLD, "nether", "srv.limit");
        s("value.global", global.describe());
        s("value.nether", nether.describe());
        s("value.globalDouble", asDouble(global));
        s("value.netherDouble", asDouble(nether));
        s("value.netherScaled", asDouble(nether) * 4.0);
        s("value.missingDefault", asDouble(m.lookup(h, SrvPermissionsScope.GLOBAL, "", "srv.missing")));
        SrvPermissionsManager g = new SrvPermissionsManager();
        SrvPermissionsHolder guest = g.holder("guest", 5L);
        g.attach(guest, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.build", Boolean.FALSE, Long.MIN_VALUE));
        s("value.negatedAsDouble", asDouble(g.lookup(guest, SrvPermissionsScope.GLOBAL, "", "srv.build")));
        s("value.depth", SrvPermissionsNode.of("srv.limit").depth());
    }

    static double asDouble(SrvPermissionsManager.SrvPermissionsHit hit) {
        return hit.node.value instanceof Number number ? number.doubleValue() : -1.0;
    }

    static void manyHolders() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder previous = m.holder("level.0", 1L);
        int depth = 0;
        for (int level = 1; level <= 40; level++) {
            SrvPermissionsHolder next = m.holder("level." + level, (long) level);
            next.addParent(previous);
            if (level % 10 == 0) {
                m.attach(next, SrvPermissionsScope.GLOBAL, "", "srv.deep." + level);
            }
            previous = next;
            depth = next.depth;
        }
        SrvPermissionsHolder top = previous;
        s("many.depth", depth);
        s("many.chain", SrvPermissionsManager.chain(top).size());
        s("many.attachments", top.attachmentCount());
        s("many.innermost", m.lookup(top, SrvPermissionsScope.GLOBAL, "", "srv.deep.10").describe());
        s("many.outermost", m.lookup(top, SrvPermissionsScope.GLOBAL, "", "srv.deep.40").describe());
        s("many.missing", m.lookup(top, SrvPermissionsScope.GLOBAL, "", "srv.deep.35").describe());
        s("many.holders", m.holders.size());
        s("many.invalidations", m.invalidations);
    }

    static void exhaustions() {
        SrvPermissionsManager m = new SrvPermissionsManager();
        SrvPermissionsHolder h = m.holder("edge", 5L);
        m.attach(h, SrvPermissionsScope.GLOBAL, "",
                new SrvPermissionsNode("srv.edge", Boolean.TRUE, Long.MAX_VALUE), Long.MAX_VALUE);
        m.advance(Long.MAX_VALUE);
        s("edge.clockMax", m.now);
        m.advance(1L);
        s("edge.clockWrapped", m.now);
        s("edge.lookup", m.lookup(h, SrvPermissionsScope.GLOBAL, "", "srv.edge").describe());
        s("edge.minusMax", Long.MIN_VALUE);
        s("edge.weightMax", m.holder("max", Long.MAX_VALUE).weight);
        s("edge.weightMin", m.holder("min", Long.MIN_VALUE).weight);
        s("edge.emptyName", m.lookup(h, SrvPermissionsScope.GLOBAL, "", "").describe());
        s("edge.dotName", m.lookup(h, SrvPermissionsScope.GLOBAL, "", "a..b").describe());
        s("edge.scopeKeys", m.holder("max", Long.MAX_VALUE).describe());
    }

    public static void main(String[] args) {
        lookups();
        inheritance();
        weights();
        contexts();
        wildcards();
        temporary();
        invalidation();
        prefixes();
        nodeOrder();
        attachmentOrder();
        values();
        manyHolders();
        exhaustions();
        ticks();
    }
}