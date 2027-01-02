# Roma

Roma is a Java virtual machine written in Go, without cgo. Gopher starts it in place of `java`, so that an owner needs no JDK for plugins. It knows nothing of Minecraft, and nothing in this folder imports the rest of the repository, so that other programs can use it too.

This file is the contract between the parts. Change it in the same commit as the code.

## Decisions

| | Decision | Because |
|---|---|---|
| 1 | A process of its own, started like `java` | A fault of the VM must not end the server or lose its worlds. The bridge, the watchdog and the restart exist already |
| 2 | The class library is that of OpenJDK 25, unchanged | Reflection, method handles, the class file API and records come with it. We write only its native methods |
| 3 | An interpreter first, a compiler for hot methods later | The interpreter is right before it is fast, and runs whatever the compiler refuses |
| 4 | The compiler makes WebAssembly for a changed wazero in `roma/wazero` | Machine code for amd64 and arm64 without cgo. The checks that Roma does not need are gone, which made code 1.4 times faster and its translation twice as fast |
| 5 | One goroutine for each Java thread, all state behind a thread pointer | Shared code must not depend on the globals of a module instance |
| 6 | Objects never move, marking runs beside the program | A pause for marking 180 MB is 70 to 140 ms, more than a tick |

Where knowledge comes from: the JVM and Java language specifications, the public documentation, `javap`, and what programs print on a real JVM. Nobody reads the C++ of HotSpot or the C of the JDK for this, or other virtual machines.

## Packages

```text
roma/classfile  reads class files                    roma/heap    objects, allocation, collector
roma/jimage     reads lib/modules of a JDK           roma/vm      classes, linking, threads, interpreter
roma/opcode     table and decoder of instructions    roma/native  native methods of the class library
roma/mem        the 4 GiB space                      roma/wasm    writes WebAssembly modules
roma/cmd/roma   the program                          roma/testdata/programs  Java programs with the output of a real JVM
```

`vm` knows `heap`, `mem`, `classfile`, `opcode`; `native` knows `vm`; only `cmd/roma` knows all. Files that touch raw memory use `unsafe`; everything else goes through `mem` and `vm` helpers.

## Space

One reservation of 4 GiB. A reference is a `uint32` offset into it (`heap.Ref`), 0 is null. Its base never changes.

| From | Size | Content |
|---|---:|---|
| 0 | 64 KiB | never accessible |
| 64 KiB | 16 MiB | what compiled code looks up: slots of methods, vtables, mirrors, answers about subclasses and interfaces. The places are in `vm/run.go` |
| 16 MiB + 64 KiB | 64 MiB | static fields |
| then | 768 MiB | thread blocks and stacks, committed for each thread |
| then | 512 MiB | memory of `Unsafe.allocateMemory` and direct buffers |
| then | to the end | heap, at most `-Xmx` |

A Java `long` address below 4 GiB means this space, anything above is foreign memory.

## Objects

```text
+0 u32 class index      +4 u32 lock word      +8 fields, or for arrays: +8 i32 length, +12 or +16 elements
```

- Objects are aligned to 8 bytes. Elements of `long[]` and `double[]` begin at 16, all others at 12.
- Fields of the super class come first. Within a class: 8 bytes, then references and 4 bytes, then 2, then 1; an 8-byte field may not straddle, a hole before it is filled with smaller fields of the same class.
- `boolean` and `byte` take 1 byte, `char` and `short` 2, references 4.
- The identity hash code is computed from the address, because objects do not move. Nothing stores it.
- Lock word: 0 is free. Bit 31 clear: bits 0..11 recursion minus one, bits 12..30 thread number (from 1). Bit 31 set: bits 0..30 number of a monitor in Go.
- A cell whose class index is 0 is free. Class index 0 is never given out.

## Values and frames

A slot has 8 bytes. `int`, `short`, `char`, `byte`, `boolean` are stored as `int32` in the low half, the high half is undefined. `float` is its 32 bits, `long` and `double` 64 bits in the first of their two slots, the second is undefined. A reference is its `uint32`, and **its high half is zero**.

The stack of a thread grows upwards in the space. The arguments on the operand stack of the caller are the first locals of the callee, nothing is copied:

```text
… caller operands │ arg 0 … arg n │ other locals │ operand stack …
                  └ locals of the callee           └ sp points to the next free slot
```

Everything else about a frame (method, pc, locals, sp of the caller) is in `Thread.frames`, a Go slice. Java calls in Java do not recurse in Go. A stack has 1 MiB, the one of the server thread what `Thread` asks for.

## Code

At the first call the bytecode of a method becomes `[]uint64`, one word for each instruction: bits 0..15 operation, 16..31 operand A, 32..63 operand B. Operations 0 to 255 are those of the JVM; above 255 are quick forms, which carry resolved operands. An instruction is replaced by one atomic store of the whole word, so other threads see the old or the new one, and both are right. Branch targets are indices into the words. `Method.PCs` maps them back.

What needs a pointer (methods, classes, constants of 64 bits, switch tables) is in slices of the class or method, B is the index. Entries are written before the instruction that uses them.

## Compiled code

The interpreter counts calls and rounds of loops. A method that is used a lot is translated in the background from its bytecode and the quick instructions, which know what was resolved: `flow.go` finds blocks, kinds and live locals, `emit.go` writes structured WebAssembly, `inline.go` the calls, `facts.go` follows what is known about values, `intrinsic.go` has methods that need no call, `run.go` is the part that runs. A loop that is hot while its method runs gets code that begins there.

- A Java method is a function `(thread, arguments…) → result`. Its slot in the one function table is at `slotsAt + 4 × method ID`, 0 while it has no code, and in the vtables of `vtablesAt`. Calls load a slot and call it, or ask Go.
- **Frames.** Each method has a frame in the stack of its thread: method ID and size, the word where it is, and a place for every local and operand. A reference goes there only before something that may collect garbage, when it is needed afterwards. A method inside of another has its frame behind that of the other, at a fixed distance, and writes its header only then. So stack traces, the collector and `getCallerClass` see what they would see without inlining. In `Thread.frames` one entry without a method stands for a run of compiled frames.
- **Leaving.** An instruction that was not resolved when the method was translated writes all values into an interpreter frame and lets the interpreter finish. When that happens often, the method is translated again. Handlers that cover themselves (`synchronized` in javac's form) are left to the interpreter when they really catch something.
- **Exceptions.** After each call the code looks at the pending exception of the thread. Go finds the handler for a context, a list of handlers that is in force, and the code goes there.
- **Inlining.** Small methods, and any code of method handles whose handle is known. The receiver of a virtual call is guessed from the last one that the interpreter has seen; a wrong guess is an ordinary call.
- **Values.** Static finals of initialised classes, final fields of records, hidden classes and `java.lang.invoke`, and `@Stable` arrays are constants. `null`, exact classes and indices that were checked are known from then on, and ways that are never taken are not written. Objects that code names are roots for ever.
- **Memory outside of the space** has addresses of 64 bits, which the changed wazero takes as they are.
- Everything that Go hands to code as `int` may have garbage in its upper half in the other direction: host functions have to cut it off.

Synchronized methods, loops inside handlers and recursion are all compiled; `jsr`, loops with several entries, class initialisers, methods over 8,000 bytes and those whose locals the VM looks for (`runWith`) are not.

Compiled methods have no WebAssembly instance of their own: they share that of the first one, and only their machine code goes into the function table. What an instruction names is resolved before its method is compiled, as far as all classes are loaded. Code that did not run while the method was interpreted is called, not put in place. An If or Else that begins with a nop seldom runs; the fork puts its code at the end of the function and lets the other ways choose the registers. A comparison, or a method whose result only an If looks at, goes to the branch directly (`fuse.go`). Each class has the classes above it in front of its vtable, which answers casts and `instanceof` with one comparison. Native methods that are called through tables or method handles have functions as well (`wrap.go`).

Class files, and the code for the interpreter, are in an arena outside of the heap of Go: they live as long as the VM and have no pointers.

## Exceptions

`Thread.exc` holds the pending exception. Every function in Go that can throw says so, returns a zero value after throwing, and its callers check `t.exc != 0` and return. There are no Go panics for Java exceptions.

## Native methods

`type Native func(t *vm.Thread, a vm.Args) uint64`. `a.Int(i)`, `a.Long(i)`, `a.Ref(i)` … read slot i; the receiver is slot 0, `long` and `double` take two slots. They are registered by `class.name+descriptor`. References that a native method allocates stay alive until it returns. What can wait (locks, files, sockets, sleep) happens inside `t.Block(func())`, in which no object may be touched.

## Threads and safepoints

States: running, blocked (inside `Block`), stopped. To stop all, the VM sets `VM.stop` and waits until no thread is running. The interpreter looks at it at backward branches, calls and allocation slow paths. Compiled code looks at a flag of its own thread where a loop begins again, and at the limit of the stack where a method begins; both are set to stop it, and every 2 ms while a thread runs, because Go cannot interrupt such code and others would wait. Loops also look at the mark that Go writes into a goroutine before it stops the world (`Wanted` in the package wasm): from then on no other goroutine runs that could set the flag, and a loop that waits for another thread would never end. A thread that leaves `Block` while the VM is stopping waits.

## Heap

Blocks of 64 KiB. A block holds cells of one size (16, 24, 32, … up to 8 KiB), or is part of a large object that has whole blocks for itself. For each block the collector has one mark bit per cell.

- **Allocation.** Each thread has for each size a run of free cells `[next, end)` that are already zero. Allocation takes the next cell and writes the class index. When the run is used up, the allocator looks for the next run of cells without mark in a block that has been swept, and clears it.
- **Marking** is snapshot at the beginning. In a pause all threads stop: runs in hand are marked as a whole, stacks are scanned, `VM.marking` is set. Then goroutines mark beside the program. Whoever overwrites a reference in an object or static field records the old value first (`heap.Pre`). Runs taken during marking are marked as a whole, so new objects survive and are never scanned. A second pause takes the rest of the records.
- **Stacks are conservative**: a slot whose value is the address of a cell with a class index keeps that object. Fields are exact: each class has the offsets of its references.
- **`Reference`**: the collector finds referents that nothing else holds, clears them after the second pause and hands the references to the thread of the class library. `Reference.get` records the referent while marking is on, because it makes a weakly held object strong.
- **Sweeping** clears the class index of dead cells before the next cycle begins, because the conservative scan must not find dead objects. Empty blocks go back to the system.

Every way to write a reference has the barrier: `putfield`, `putstatic`, `aastore`, `arraycopy`, `clone` into old objects, `Unsafe`, `VarHandle`, and native code through `vm` helpers.

## Classes

The boot loader is in Go and reads `lib/modules`. All others are Java and come through `defineClass`. Classes are never unloaded. Loading, linking and initialisation follow chapter 5 of the specification. Initialisation uses a lock for each class and is done at the first `new`, `getstatic`, `putstatic` or `invokestatic`, which then become quick.

`MethodHandle` is the Java code of the library. The VM has `invokeBasic`, `linkToStatic`, `linkToSpecial`, `linkToVirtual`, `linkToInterface`, the natives of `MethodHandleNatives` and `VarHandle`, and calls `MethodHandleNatives.linkMethod`, `linkCallSite`, `linkDynamicConstant`, `findMethodHandleType` and `linkMethodHandleConstant`.

Virtual threads use the path of the library for a VM without continuations: each is a thread bound to a goroutine.

## Tests

HotSpot is the oracle. `roma/testdata/programs/NAME.java` are run on both, and the output has to be the same. Modes of the VM for tests: `-Xroma:gc=stress` collects all the time and writes garbage behind the ends of stacks, `-Xroma:int` never compiles, `-Xroma:eager` compiles at the third call, before it goes on. `-Xroma:count=FILE` counts what compiled code asks Go for, `-Xroma:profile=FILE` tells where the time goes, `-Xroma:trace` says what is compiled, what is refused and why a call is not put into its caller. `ROMA_OPTIONS` gives options to a VM that another program starts; `ROMA_CRASH` and `ROMA_CODE` name files for what Go says about a crash and for the machine code.

## Order of work

1. Classes, interpreter, natives until the library boots and prints. Then the programs for the language and the library.
2. Threads and the collector, all programs under stress.
3. The plugin host of Gopher on Roma without a JDK, first plugins. Speed and memory are recorded from here on.
4. The compiler. Done; code is on average about four times slower than HotSpot in small loops that HotSpot folds away, and close to it where memory or calls into the library dominate.
5. Native libraries of plugins in Go, server internals, `java.desktop`, extractor and helper.
6. Cache of machine code, snapshot of the booted heap, long runs, default.

Known gaps: classes are never unloaded, so each reload of a plugin keeps what the old one had (a few MiB); gray images are drawn through their colors, where a real JVM copies the gray values; compiled frames keep references that are dead until the method returns (the collector reads all places of a frame); handles of native libraries exist only for what is in `roma/lib`; the class verifier is that of the library for the code it makes, not for classes from outside.

## In the process of the server

The plugins of Gopher run in the process of the server itself. There is no second process, no shared memory with rings, and nobody has to be woken: the goroutine of the tick calls Java, and Java calls Go.

**The tick thread.** The server thread of Java has no goroutine of its own. The goroutine of the tick is that thread while it is in Java (`Thread.Invoke`), and leaves the world of the VM (`Block`) for the rest of the tick, so that a collection never waits for it. An event is a call of a Java method; an op of a plugin is a native method. Events inside of ops inside of events are recursion, as they are now.

Steps on the way, each of which has to pass the same checks: (1) done: the VM runs in the process and talks through the rings as a process did. (2) The server thread becomes a coroutine of the tick goroutine, so that handing over costs a switch and nobody spins or is woken. (3) Plain calls without records.

With (2) the goroutine of the tick stands still while Java runs, but ops of other plugin threads need it, and the server thread may just be waiting for such a thread. So whenever the server thread waits (`Block`) or is asked to stop at a safepoint, it does that work itself: it has the tick goroutine's place.

**What stays.** The messages of `bridge/idl` with their readers and writers, so that both sides keep their generated code. They are written into memory that both see. A later step may leave them out for the events that come most often.

**What belongs to the process, and not to a VM any more:**

| Thing | Rule |
|---|---|
| `System.exit`, `Runtime.halt` | end the VM. The server sees a lost plugin host, as it does when a process ends |
| signals, SIGQUIT | belong to the server, which asks the VM for a dump |
| standard output, standard error, working folder, environment | are given to the VM by options. A native method never uses those of the process |
| settings of Go's collector, limits of memory | are set by the server alone |
| files, sockets, processes that Java has opened | are known to the VM, which closes them when it ends |
| state in package variables of `roma/native` | moves into the VM, as there are several VMs one after the other |

**When something goes wrong.** A process could be killed. A VM has to be able to end itself whatever its threads do:

1. `VM.Kill` makes every thread throw an error that Java code cannot catch, at its next safepoint: compiled loops look at the guard of their goroutine, the interpreter at `VM.stop`, and everything that waits in `Block` has a channel that wakes it.
2. A Go panic or a fault in compiled code ends the VM and not the server. Each goroutine that runs Java recovers, writes a report, and kills its VM.
3. Nothing of the server may be reached through the memory of the VM: compiled code can only touch the 4 GiB of its own space, as every address in it has 32 bits. Worlds are given out as copies or read-only views.
4. What cannot be recovered is known and has a test that shows it: fatal errors of Go (concurrent map writes, no memory, a deadlock inside of the runtime), and a memory fault in compiled code, as Go cannot unwind its stack. Compiled code only reaches the space of the VM, so the way to make such faults impossible is to let all of that space be readable.

**What has to pass before this is used.** All of it in one run with the same binary, and with the numbers in the report:

| Check | Passes when |
|---|---|
| programs against a real JVM | all the same, on Linux and Windows |
| both stress modes | all the same |
| plugins together, and each plugin test of `cmd/gopher` | all pass, with the VM in the process |
| hunt: 50 starts with bots | no hang, no start above twice the median |
| long run: 8 hours with 50 bots and 12 plugins | no hang, no growth of memory in the last 6 hours, no tick above 50 ms that the VM causes |
| faults: endless loop, deadlock, `System.exit`, stack overflow, no memory, panic in a native method, at each of start, event, op, asynchronous task and stop | the server goes on, the world is saved, the plugins start again, and after 100 rounds no goroutine, file or memory is left |
| race detector | programs and plugin tests without a report, interpreted |
| ticks and memory, 5 rounds in turns with HotSpot | written down, not guessed |
