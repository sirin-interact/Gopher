package main

import (
	"embed"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

//go:embed support/*.java
var support embed.FS

var javaReserved = strings.Fields(`abstract assert boolean break byte case catch char class const continue default do double else enum extends
	final finally float for goto if implements import instanceof int interface long native new package private protected public return short
	static strictfp super switch synchronized this throw throws transient try void volatile while true false null _
	port req ans calls number in out ret`)

func javaName(name string) string {
	if slices.Contains(javaReserved, name) {
		return name + "_"
	}
	return name
}

// javaPrimitives maps a type to its Java type, the boxed form and the method of In and Out.
var javaPrimitives = map[string][3]string{
	"bool": {"boolean", "Boolean", "bool"}, "u8": {"int", "Integer", "u8"}, "i8": {"byte", "Byte", "i8"}, "u16": {"int", "Integer", "u16"},
	"i16": {"short", "Short", "i16"}, "u32": {"int", "Integer", "i32"}, "i32": {"int", "Integer", "i32"}, "i64": {"long", "Long", "i64"},
	"f32": {"float", "Float", "f32"}, "f64": {"double", "Double", "f64"}, "str": {"String", "String", "str"}, "bytes": {"byte[]", "byte[]", "bytes"},
	"uuid": {"UUID", "UUID", "uuid"}, "text": {"byte[]", "byte[]", "bytes"}, "nbt": {"byte[]", "byte[]", "bytes"}, "item": {"Item", "Item", "item"},
	"state": {"int", "Integer", "i32"}, "pos": {"Pos", "Pos", "pos"}, "vec": {"Vec", "Vec", "vec"}, "world": {"int", "Integer", "i32"},
	"entity": {"int", "Integer", "i32"}, "player": {"int", "Integer", "i32"}, "inv": {"int", "Integer", "i32"},
}

var javaArrays = map[string]string{"i32": "ints", "i16": "shorts", "f64": "doubles"}

func javaArray(t typeRef) (elem, method string) {
	p := javaPrimitives[t.name]
	return p[0], javaArrays[p[2]]
}

func javaType(t typeRef) string {
	switch {
	case t.list != nil:
		if elem, method := javaArray(*t.list); method != "" {
			return elem + "[]"
		}
		return "List<" + javaBoxed(*t.list) + ">"
	case t.opt != nil:
		return javaBoxed(*t.opt)
	}
	if p, ok := javaPrimitives[t.name]; ok {
		return p[0]
	}
	return t.name
}

func javaBoxed(t typeRef) string {
	if p, ok := javaPrimitives[t.name]; ok {
		return p[1]
	}
	return javaType(t)
}

func javaRef(class, method string, t typeRef) string {
	if p, ok := javaPrimitives[t.name]; ok {
		return class + "::" + p[2]
	}
	return t.name + "::" + method
}

func javaWrite(out, expr string, t typeRef) string {
	switch {
	case t.list != nil:
		if _, method := javaArray(*t.list); method != "" {
			return fmt.Sprintf("%s.%s(%s);", out, method, expr)
		}
		return fmt.Sprintf("%s.list(%s, %s);", out, expr, javaRef("Out", "write", *t.list))
	case t.opt != nil:
		return fmt.Sprintf("%s.opt(%s, %s);", out, expr, javaRef("Out", "write", *t.opt))
	}
	if p, ok := javaPrimitives[t.name]; ok {
		return fmt.Sprintf("%s.%s(%s);", out, p[2], expr)
	}
	return fmt.Sprintf("%s.write(%s, %s);", t.name, out, expr)
}

func javaRead(in string, t typeRef) string {
	switch {
	case t.list != nil:
		if _, method := javaArray(*t.list); method != "" {
			return in + "." + method + "()"
		}
		return fmt.Sprintf("%s.list(%s)", in, javaRef("In", "read", *t.list))
	case t.opt != nil:
		return fmt.Sprintf("%s.opt(%s)", in, javaRef("In", "read", *t.opt))
	}
	if p, ok := javaPrimitives[t.name]; ok {
		return in + "." + p[2] + "()"
	}
	return t.name + ".read(" + in + ")"
}

func (g *source) java() []byte {
	body := g.String()
	var imports []string
	for _, c := range []string{"List", "UUID"} {
		if strings.Contains(body, " "+c) || strings.Contains(body, "("+c) || strings.Contains(body, "<"+c) {
			imports = append(imports, "import java.util."+c+";")
		}
	}
	head := banner + "package gopher.gen;\n\n"
	if len(imports) > 0 {
		head += strings.Join(imports, "\n") + "\n\n"
	}
	return []byte(head + body)
}

func (s *schema) javaFiles() (map[string][]byte, error) {
	files := map[string][]byte{}
	entries, err := fs.ReadDir(support, "support")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		src, err := support.ReadFile(path.Join("support", e.Name()))
		if err != nil {
			return nil, err
		}
		files[e.Name()] = append([]byte(banner), src...)
	}
	for _, e := range s.enums {
		files[e.name+".java"] = javaEnum(e)
	}
	for _, st := range s.structs {
		files[st.name+".java"] = javaRecord(st)
	}
	files["Layout.java"] = s.javaLayout()
	files["WorldLayout.java"] = javaWorldLayout()
	files["Stack.java"] = javaStack()
	files["Core.java"] = s.javaCore()
	files["Calls.java"] = s.javaCalls()
	files["Events.java"] = s.javaEvents()
	return files, nil
}

func javaEnum(e enum) []byte {
	g := &source{}
	g.p("public enum %s {", e.name)
	for i, v := range e.values {
		sep := ","
		if i == len(e.values)-1 {
			sep = ";"
		}
		g.p("    %s%s", strings.ToUpper(v), sep)
	}
	g.p("")
	g.p("    private static final %s[] ALL = values();\n", e.name)
	g.p("    static void write(Out out, %s v) {", e.name)
	g.p("        out.u8(v.ordinal());")
	g.p("    }\n")
	g.p("    public static %s read(In in) {", e.name)
	g.p("        return ALL[in.u8()];")
	g.p("    }")
	g.p("}")
	return g.java()
}

func javaRecord(st structure) []byte {
	g := &source{}
	var params, reads []string
	for _, f := range st.fields {
		params = append(params, javaType(f.typ)+" "+javaName(f.name))
		reads = append(reads, javaRead("in", f.typ))
	}
	g.p("public record %s(%s) {", st.name, strings.Join(params, ", "))
	g.p("    static void write(Out out, %s v) {", st.name)
	for _, f := range st.fields {
		g.p("        %s", javaWrite("out", "v."+javaName(f.name)+"()", f.typ))
	}
	g.p("    }\n")
	g.p("    static %s read(In in) {", st.name)
	g.p("        return new %s(%s);", st.name, strings.Join(reads, ", "))
	g.p("    }")
	g.p("}")
	return g.java()
}

func (s *schema) javaLayout() []byte {
	g := &source{}
	g.p("/** The shared memory region. Down is core to host, up is host to core. */")
	g.p("public final class Layout {")
	g.p("    public static final long SCHEMA = %#xL;", s.hash)
	g.p("    public static final long MAGIC = %#xL;", uint64(ring.Magic))
	for _, c := range []struct {
		name  string
		value int
	}{
		{"VERSION", ring.Version}, {"OFF_MAGIC", ring.OffMagic}, {"OFF_VERSION", ring.OffVersion}, {"OFF_CHANNELS", ring.OffChannels},
		{"OFF_SIZE", ring.OffSize}, {"OFF_SCHEMA", ring.OffSchema}, {"OFF_SESSION", ring.OffSession}, {"OFF_SPIN", ring.OffSpin}, {"OFF_PACKET_LANES", ring.OffPacketLanes},
		{"OFF_PACKET_EPOCH", ring.OffPacketEpoch}, {"OFF_PIPELINES", ring.OffPipelines}, {"PACKET_IDS", ring.PacketIDs},
		{"OFF_TABLE", ring.OffTable}, {"TABLE_STRIDE", ring.TableStride}, {"TABLE_CONTROL", ring.TableControl}, {"TABLE_DOWN_LOG2", ring.TableDownLog2},
		{"TABLE_UP_LOG2", ring.TableUpLog2}, {"TABLE_DOWN", ring.TableDown}, {"TABLE_UP", ring.TableUp}, {"TABLE_FRAGMENT", ring.TableFragment},
		{"OFF_PLUGIN", ring.OffPlugin}, {"OFF_EVENT", ring.OffEvent}, {"OFF_SINCE", ring.OffSince}, {"OFF_DEPTH", ring.OffDepth},
		{"OFF_HEARTBEAT", ring.OffHeartbeat}, {"OFF_ROSTER", ring.OffRoster}, {"OFF_THREADS", ring.OffThreads}, {"THREADS", ring.Threads}, {"THREAD_STRIDE", ring.ThreadStride},
		{"THREAD_GIVEN", ring.ThreadGiven}, {"THREAD_DONE", ring.ThreadDone}, {"THREAD_TASKS", ring.ThreadTasks}, {"OFF_WANTED", ring.OffWanted}, {"WANTED_BITS", ring.WantedBits},
		{"CONTROL_STRIDE", ring.ControlStride}, {"CTL_TAIL", ring.CtlTail}, {"CTL_ISSUED", ring.CtlIssued},
		{"CTL_HEAD", ring.CtlHead}, {"CTL_CONSUMER", ring.CtlConsumer}, {"CTL_PRODUCER", ring.CtlProducer}, {"OFF_SECTIONS", ring.OffSections},
		{"SECTIONS", ring.Sections}, {"OFF_LATENCIES", ring.OffLatencies},
		{"OFF_WORLD_COUNTS", ring.OffWorldCounts}, {"WORLD_SLOTS", ring.WorldSlots},
		{"OFF_PLAYER_WORLDS", ring.OffPlayerWorlds}, {"OFF_INVENTORIES", ring.OffInventories},
		{"OFF_INPUTS", ring.OffInputs}, {"OFF_ATTRIBUTES", ring.OffAttributes}, {"PLAYER_SLOTS", ring.PlayerSlots},
		{"OFF_DATA", ring.OffData}, {"CALL_FLAG", ring.CallFlag}, {"MAIN_CHANNEL", ring.MainChannel}, {"ASYNC_CHANNEL", ring.AsyncChannel},
		{"PACKET_CHANNEL", ring.PacketChannel}, {"PACKET_OPEN", ring.PacketOpen}, {"PACKET_ANSWER", ring.PacketAnswer}, {"PACKET_IN", ring.PacketIn},
		{"PACKET_OUT", ring.PacketOut}, {"PACKET_INJECT", ring.PacketInject}, {"PACKET_MARK", ring.PacketMark}, {"PACKET_DIVERT", ring.PacketDivert},
		{"PACKET_PLAYING", ring.PacketPlaying}, {"PACKET_CLOSE", ring.PacketClose}, {"PACKET_ADMIT", ring.PacketAdmit},
		{"PACKET_DEFINE", ring.PacketDefine}, {"PACKET_CHUNK", ring.PacketChunk}, {"PACKET_ECHO", ring.PacketEcho},
		{"PACKET_FRAME", ring.PacketFrame}, {"PACKET_INTEREST", ring.PacketInterest},
		{"ANSWER_DIVERT", ring.AnswerDivert}, {"ANSWER_CHUNKS", ring.AnswerChunks}, {"ANSWER_FRAMES", ring.AnswerFrames},
		{"CHUNK_SLOTS", ring.ChunkSlots}, {"MAX_CHUNK_BODY", ring.MaxChunkBody},
		{"CALL", int(ring.Call)}, {"RETURN", int(ring.Return)}, {"ONEWAY", int(ring.Oneway)}, {"PAD", int(ring.Pad)}, {"ERROR", int(ring.Error)},
		{"EVENT", int(ring.Event)}, {"PREWAKE", int(ring.Prewake)}, {"HELLO", int(ring.Hello)}, {"MORE", ring.More}, {"UNSETTLED", ring.Unsettled}, {"HEADER", ring.HeaderSize},
	} {
		g.p("    public static final int %s = %#x;", c.name, c.value)
	}
	g.p("")
	g.p("    private Layout() {}\n")
	g.p("    /** Offset of the revision counter of a section. */")
	g.p("    public static long section(int world, int x, int y, int z) {")
	g.p("        int slot = (x & 15 | (z & 15) << 4 | (y & 15) << 8) ^ (world * %#x >>> %d);", ring.SectionMix, ring.SectionShift)
	g.p("        return OFF_SECTIONS + slot * 4L;")
	g.p("    }")
	g.p("}")
	return g.java()
}

// javaWorldLayout is for the memory of worlds, which has nothing to do with the schema.
func javaWorldLayout() []byte {
	g := &source{}
	g.p("/** The memory in which the core has the blocks of all worlds, see Directory in internal/domain/world. */")
	g.p("public final class WorldLayout {")
	for _, c := range world.DirectoryConstants() {
		if c.Value > math.MaxUint32 {
			g.p("    public static final long %s = %#xL;", c.Name, c.Value)
		} else {
			g.p("    public static final int %s = %#x;", c.Name, c.Value)
		}
	}
	g.p("")
	g.p("    private WorldLayout() {}")
	g.p("}")
	return g.java()
}

const (
	stackLocals = 2048 // of 16 bytes each
	stackSteps  = 48   // enough bytecode to keep the JIT from inlining the method
)

// javaStack makes a method whose unused locals form a huge frame. The JVM checks on entry that the frame fits, which costs a
// few nanoseconds and reserves far more than a recursive probe. Compiled code has no such frame, but still checks for it when the
// method contains a call, because it may have to fall back to the interpreter there. That is why check calls itself in a branch
// that is never taken.
func javaStack() []byte {
	g := &source{}
	g.p("final class Stack {")
	g.p("    private Stack() {}\n")
	g.p("    /** Throws StackOverflowError unless %d KiB are left, so that the transport never runs out halfway. */", stackLocals*16/1024)
	g.p("    static int check(int x) {")
	for i := 0; i < stackLocals; i += 16 {
		names := make([]string, 16)
		for j := range names {
			names[j] = fmt.Sprintf("v%d", i+j)
		}
		g.p("        long %s;", strings.Join(names, ", "))
	}
	g.p("        if (x == Integer.MIN_VALUE) {")
	g.p("            x = check(x + 1);")
	for i := range stackSteps {
		g.p("            x = x * %d + (x >>> %d);", 2*i+3, i%31+1)
	}
	g.p("        }")
	g.p("        return x;")
	g.p("    }")
	g.p("}")
	return g.java()
}

// javaParams flattens positions and vectors so that callers need no object for them.
func javaParams(m method, flat bool) (params, writes []string) {
	for _, f := range m.params {
		name := javaName(f.name)
		elem := map[string][2]string{"pos": {"int", "i32"}, "vec": {"double", "f64"}}[f.typ.name]
		if !flat || elem[0] == "" {
			params = append(params, javaType(f.typ)+" "+name)
			writes = append(writes, javaWrite("req", name, f.typ))
			continue
		}
		for _, axis := range []string{"X", "Y", "Z"} {
			params = append(params, elem[0]+" "+f.name+axis)
			writes = append(writes, fmt.Sprintf("req.%s(%s);", elem[1], f.name+axis))
		}
	}
	return params, writes
}

func (m method) javaName() string {
	if m.group == "" {
		return javaName(m.name)
	}
	return m.group + strings.ToUpper(m.name[:1]) + m.name[1:]
}

func (m method) javaResult() string {
	if m.result == nil {
		return "void"
	}
	return javaType(*m.result)
}

func (s *schema) javaCore() []byte {
	g := &source{}
	g.p("/** The ops of the core. Handles of worlds, entities, players and inventories are ints. */")
	g.p("public final class Core {")
	g.p("    private final Link link;\n")
	g.p("    public Core(Link link) {")
	g.p("        this.link = link;")
	g.p("    }\n")
	g.p("    /** See {@link Link#moment}. */")
	g.p("    public long moment() {")
	g.p("        return link.moment();")
	g.p("    }\n")
	g.p("    /** See {@link Link#lastMoment}. */")
	g.p("    public long lastMoment() {")
	g.p("        return link.lastMoment();")
	g.p("    }")
	for _, m := range s.methods {
		if m.kind != "op" {
			continue
		}
		params, writes := javaParams(m, true)
		g.p("")
		g.p("    /** %s. */", strings.ToUpper(m.note()[:1])+m.note()[1:])
		g.p("    public %s %s(%s) {", m.javaResult(), m.javaName(), strings.Join(params, ", "))
		g.p("        Stack.check(%d);", m.number)
		g.p("        Port port = link.port(Link.%s);", strings.ToUpper(m.thread))
		if len(writes) > 0 {
			g.p("        Out req = port.out;")
		}
		for _, w := range writes {
			g.p("        %s", w)
		}
		switch {
		case m.oneway:
			g.p("        port.send(%d);", m.number)
		case m.result == nil:
			g.p("        port.call(%d);", m.number)
		default:
			send := "call"
			if m.pure {
				send = "ask"
			}
			g.p("        In ans = port.%s(%d);", send, m.number)
			g.p("        return %s;", javaRead("ans", *m.result))
		}
		g.p("    }")
	}
	g.p("}")
	return g.java()
}

func (s *schema) javaCalls() []byte {
	g := &source{}
	g.p("/** What the core asks of the host, on the server thread. */")
	g.p("public interface Calls {")
	for _, m := range s.methods {
		if m.kind != "op" {
			params, _ := javaParams(m, false)
			g.p("    /** %s. */", strings.ToUpper(m.note()[:1])+m.note()[1:])
			g.p("    %s %s(%s);\n", m.javaResult(), m.javaName(), strings.Join(params, ", "))
		}
	}
	g.p("    /** Runs a call or note. out holds nothing but the result afterwards. */")
	g.p("    static void run(Calls calls, int number, In in, Out out) {")
	g.p("        switch (number) {")
	for _, m := range s.methods {
		if m.kind == "op" {
			continue
		}
		g.p("            case %d -> {", m.number)
		var names []string
		for _, f := range m.params {
			g.p("                %s %s = %s;", javaType(f.typ), javaName(f.name), javaRead("in", f.typ))
			names = append(names, javaName(f.name))
		}
		g.p("                in.end();")
		call := fmt.Sprintf("calls.%s(%s)", m.javaName(), strings.Join(names, ", "))
		if m.result == nil {
			g.p("                %s;", call)
			g.p("                out.reset();")
		} else {
			g.p("                %s ret = %s;", m.javaResult(), call)
			g.p("                out.reset();")
			g.p("                %s", javaWrite("out", "ret", *m.result))
		}
		g.p("            }")
	}
	g.p("            default -> throw new IllegalArgumentException(\"unknown call \" + number);")
	g.p("        }")
	g.p("    }")
	g.p("}")
	return g.java()
}

func (s *schema) javaEvents() []byte {
	g := &source{}
	g.p("/** One class per event. */")
	g.p("public final class Events {")
	g.p("    private Events() {}\n")
	g.p("    public static Event read(int number, In in) {")
	g.p("        Event e = switch (number) {")
	for _, e := range s.events {
		g.p("            case %d -> new %s(in);", e.number, e.name)
	}
	g.p("            default -> throw new IllegalArgumentException(\"unknown event \" + number);")
	g.p("        };")
	g.p("        in.end();")
	g.p("        return e;")
	g.p("    }")
	for _, e := range s.events {
		g.p("")
		g.p("    public static final class %s extends Event {", e.name)
		g.p("        public static final int NUMBER = %d;", e.number)
		for _, f := range e.fields {
			final := "final "
			if f.mut {
				final = ""
			}
			g.p("        private %s%s %s;", final, javaType(f.typ), javaName(f.name))
		}
		g.p("")
		g.p("        %s(In in) {", e.name)
		g.p("            super(NUMBER, %t);", e.cancel)
		for _, f := range e.fields {
			g.p("            this.%s = %s;", javaName(f.name), javaRead("in", f.typ))
		}
		g.p("        }\n")
		bit := 0
		for _, f := range e.fields {
			name := javaName(f.name)
			g.p("        public %s %s() {", javaType(f.typ), name)
			g.p("            return this.%s;", name)
			g.p("        }\n")
			if f.mut {
				g.p("        public void %s(%s v) {", name, javaType(f.typ))
				g.p("            this.%s = v;", name)
				g.p("            changed |= %#x;", uint32(1)<<bit)
				g.p("        }\n")
				bit++
			}
		}
		g.p("        @Override")
		g.p("        void body(Out out) {")
		for i, f := range e.mutable() {
			g.p("            if ((changed & %#x) != 0) {", uint32(1)<<i)
			g.p("                %s", javaWrite("out", "this."+javaName(f.name), f.typ))
			g.p("            }")
		}
		g.p("        }")
		g.p("    }")
	}
	g.p("}")
	return g.java()
}
