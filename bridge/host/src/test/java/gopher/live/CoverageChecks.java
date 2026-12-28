package gopher.live;

import static gopher.value.Check.same;

import gopher.boot.HostContext;
import gopher.live.entity.EntityKinds;
import gopher.live.entity.Properties;
import gopher.live.inventory.Inventories;
import gopher.live.inventory.SlotNames;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.TileProperties;
import gopher.synth.MethodRef;
import gopher.synth.Synthesizer;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.instruction.InvokeDynamicInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.World;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.Scoreboard;

/** Which methods of the live objects are left to the answer for methods that nobody has written. */
final class CoverageChecks {
    private static final Set<String> SEEN = new HashSet<>();

    private static Collection<String> unwritten;

    private static final String NEEDED = "/gopher/live/needed-methods.txt";

    private CoverageChecks() {}

    /** All others are left to the answer for methods that nobody has written. */
    public static void methodsThatManyPluginsCallAreWritten() throws ReflectiveOperationException, IOException {
        Collection<String> missing = missing();
        Files.write(HostContext.current().serverFolder().resolve("unwritten.txt"), missing);
        Set<String> needed = new TreeSet<>(missing);
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                CoverageChecks.class.getResourceAsStream(NEEDED), StandardCharsets.UTF_8))) {
            needed.retainAll(lines.lines().toList());
        }
        same(Set.of(), needed);
    }

    /** What is written answers with what its method promises, for every type of entity. */
    public static void writtenMethodsKeepTheirPromise() throws ReflectiveOperationException {
        Set<String> skipped = new HashSet<>();
        missing().forEach(method -> skipped.add(method.substring(method.lastIndexOf('.') + 1)));
        Set<String> failed = new TreeSet<>();
        for (EntityType type : EntityType.values()) {
            if (type == EntityType.PLAYER || type == EntityType.UNKNOWN || !type.isSpawnable()) {
                continue;
            }
            Entity entity = Bukkit.getEntity(EntityChecks.uuidOf(type));
            for (Method method : entity.getClass().getMethods()) {
                String name = method.getName() + MethodType.methodType(method.getReturnType()).descriptorString();
                if (method.getParameterCount() > 0 || !method.getName().matches("(get|is|has|can)[A-Z].*") || skipped.contains(name)) {
                    continue;
                }
                method.setAccessible(true);
                try {
                    method.invoke(entity);
                } catch (InvocationTargetException e) {
                    if (e.getCause() instanceof ClassCastException || e.getCause() instanceof NullPointerException) {
                        failed.add(type + "." + method.getName() + ": " + e.getCause());
                    }
                }
            }
            entity.remove();
        }
        same(Set.of(), failed);
    }

    /** Owner, name and descriptor of every method that has no body of ours. */
    private static Collection<String> missing() throws ReflectiveOperationException {
        if (unwritten == null) {
            unwritten = findMissing();
        }
        return unwritten;
    }

    private static Collection<String> findMissing() throws ReflectiveOperationException {
        Set<String> missing = new TreeSet<>();
        Synthesizer synthesizer = HostContext.current().synthesizer();
        World world = Bukkit.getWorlds().getFirst();
        Player player = LiveChecks.player("Alice");
        OfflinePlayer stranger = Live.players().unknown(player.getUniqueId(), "Somebody");
        Scoreboard board = Bukkit.getScoreboardManager().getMainScoreboard();
        Objective objective = board.registerNewObjective("covered", "dummy", Component.empty());
        for (Object object : List.of(board, objective, objective.getScore("Alice"), board.registerNewTeam("covered"), Bukkit.getServer(), Bukkit.getUnsafe(), world, world.getChunkAt(0, 0), world.getBlockAt(0, 0, 0),
                world.getWorldBorder(), world.getChunkAt(0, 0).getChunkSnapshot(), player, stranger,
                player.getInventory(), player.getOpenInventory(), Bukkit.getBanList(org.bukkit.BanList.Type.IP),
                Bukkit.getBanList(org.bukkit.BanList.Type.PROFILE), Bukkit.createBossBar("", BarColor.RED, BarStyle.SOLID),
                world.getBlockAt(0, 0, 0).getState())) {
            collect(object.getClass(), missing);
        }
        EntityKinds.classes(synthesizer).forEach(type -> collect(type, missing));
        BlockStates.classes().forEach(type -> collect(type, missing));
        for (InventoryType type : InventoryType.values()) {
            collect(Inventories.classFor(type), missing);
        }
        return missing;
    }

    private static void collect(Class<?> type, Set<String> missing) {
        for (Class<?> each = type; each != null; each = each.getSuperclass()) {
            if (!HostContext.current().loader().generates(each.getName()) || !SEEN.add(each.getName())) {
                continue;
            }
            ClassModel model = ClassFile.of().parse(HostContext.current().loader().classFile(each.getName()));
            model.methods().forEach(method -> method.code().ifPresent(code -> code.forEach(instruction -> {
                if (instruction instanceof InvokeDynamicInstruction call) {
                    boolean generic = call.bootstrapMethod().methodName().equals("generic");
                    String owner = (String) call.bootstrapArgs().get(generic ? 1 : 0);
                    String name = method.methodName().stringValue();
                    if (!generic || !covered(owner, name, method.methodTypeSymbol())) {
                        missing.add(owner.replace('.', '/') + "." + name + method.methodType().stringValue());
                    }
                }
            })));
        }
    }

    private static boolean covered(String owner, String name, MethodTypeDesc type) {
        MethodRef method = new MethodRef(owner, name, MethodType.methodType(
                typeOf(type.returnType()), Arrays.stream(type.parameterArray()).map(CoverageChecks::typeOf).toList()));
        return Properties.covers(method) || TileProperties.covers(method) || SlotNames.covers(method);
    }

    private static Class<?> typeOf(ClassDesc type) {
        try {
            return type.resolveConstantDesc(MethodHandles.privateLookupIn(CoverageChecks.class, MethodHandles.lookup()));
        } catch (ReflectiveOperationException e) {
            return Object.class;
        }
    }
}
