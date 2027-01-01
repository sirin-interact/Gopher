# Roma

Roma is a Java virtual machine written in Go, without cgo. Gopher starts it in place of `java`, so that an owner needs no JDK for plugins. It knows nothing of Minecraft, and nothing in this folder imports the rest of the repository, so that other programs can use it too.

This file is the contract between the parts. Change it in the same commit as the code.

## Decisions

| | Decision | Because |
|---|---|---|
| 1 | A process of its own, started like `java` | A fault of the VM must not end the server or lose its worlds. The bridge, the watchdog and the restart exist already |
| 2 | The class library is that of OpenJDK 25, unchanged | Reflection, method handles, the class file API and records come with it. We write only its native methods |
| 3 | An interpreter first, a compiler for hot methods later | The interpreter is right before it is fast, and runs whatever the compiler refuses |
| 4 | The compiler makes WebAssembly for wazero | Machine code for amd64 and arm64 without cgo |
| 5 | One goroutine for each Java thread, all state behind a thread pointer | Shared code must not depend on the globals of a module instance |
| 6 | Objects never move, marking runs beside the program | A pause for marking 180 MB is 70 to 140 ms, more than a tick |

Where knowledge comes from: the JVM and Java language specifications, the public documentation, `javap`, and what programs print on a real JVM. Nobody reads the C++ of HotSpot or the C of the JDK for this, or other virtual machines.

## Packages

```text
roma/classfile  reads class files                    roma/heap    objects, allocation, collector
roma/jimage     reads lib/modules of a JDK           roma/vm      classes, linking, threads, interpreter
roma/opcode     table and decoder of instructions    roma/native  native methods of the class library
roma/mem        the 4 GiB space                      roma/jit     hot methods to WebAssembly
roma/cmd/roma   the program                          roma/testdata/programs  Java programs with the output of a real JVM
```

`vm` knows `heap`, `mem`, `classfile`, `opcode`; `native` knows `vm`; only `cmd/roma` knows all. Files that touch raw memory use `unsafe`; everything else goes through `mem` and `vm` helpers.

## Space

One reservation of 4 GiB. A reference is a `uint32` offset into it (`heap.Ref`), 0 is null. Its base never changes.

| From | Size | Content |
|---|---:|---|
| 0 | 64 KiB | never accessible |
| 64 KiB | 16 MiB | class blocks, 256 bytes for each class, for compiled code |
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

## Exceptions

`Thread.exc` holds the pending exception. Every function in Go that can throw says so, returns a zero value after throwing, and its callers check `t.exc != 0` and return. There are no Go panics for Java exceptions.

## Native methods

`type Native func(t *vm.Thread, a vm.Args) uint64`. `a.Int(i)`, `a.Long(i)`, `a.Ref(i)` … read slot i; the receiver is slot 0, `long` and `double` take two slots. They are registered by `class.name+descriptor`. References that a native method allocates stay alive until it returns. What can wait (locks, files, sockets, sleep) happens inside `t.Block(func())`, in which no object may be touched.

## Threads and safepoints

States: running, blocked (inside `Block`), stopped. To stop all, the VM sets `VM.stop` and waits until no thread is running. The interpreter looks at it at backward branches, calls and allocation slow paths; compiled code counts down a number instead, because a goroutine in machine code that cannot be preempted would keep everybody from setting a flag. A thread that leaves `Block` while the VM is stopping waits.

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

HotSpot is the oracle. `roma/testdata/programs/NAME.java` has beside it what a real JVM prints. Modes of the VM for tests: `-Xroma:gc=stress` collects at every slow allocation and fills dead cells with garbage, `-Xroma:int` never compiles, `-Xroma:jit=eager` compiles at the first call.

## Order of work

1. Classes, interpreter, natives until the library boots and prints. Then the programs for the language and the library.
2. Threads and the collector, all programs under stress.
3. The plugin host of Gopher on Roma without a JDK, first plugins. Speed and memory are recorded from here on.
4. The compiler. Measured against HotSpot before it grows: when compiled code is on average more than four times slower, the approach is looked at again.
5. Native libraries of plugins in Go, server internals, `java.desktop`, extractor and helper.
6. Cache of machine code, snapshot of the booted heap, long runs, default.
