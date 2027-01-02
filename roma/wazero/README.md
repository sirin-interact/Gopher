# wazero, changed for Roma

This is a part of [wazero](https://github.com/tetratelabs/wazero) v1.12.0, which is under the Apache License 2.0 (see LICENSE and NOTICE). Changed:

- Packages, tests and the interpreter that Roma does not use are gone, and the paths of the packages are different.
- Code does not check whether accesses to the memory are inside of it and aligned. Roma reserves the whole range that a base and an offset can reach.
- The base of the memory is loaded once in each function, as the memory of Roma never moves.
- An address of 64 bits is one of the process itself, not of the memory.
- On amd64, addresses that are constants of 2 GiB or more are right.
- The context of CompileModule can have a function that gets the machine code.
- Code calls one Go function for everything, which SetHost of a function gives. Listeners, snapshots and the like do not work, and panics stay panics.
- Calls through the function table do not check the index and the type.
- Modules without exports forget their sections when they are instantiated.
- The memory of the compiler is used again for the next module, and only modules with exports can be entered from Go.
- Install adds a function to the table without a module instance of its own.
- A nop at the beginning of an if or an else says that it seldom runs, and its code goes to the end of the function.

So only run WebAssembly that Roma has made.
