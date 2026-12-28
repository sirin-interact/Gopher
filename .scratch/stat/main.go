package main

import (
	"fmt"
	"os"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
)

func main() {
	p := "D:/Gopher/dev/constants/packs/" + os.Args[1] + ".gvp"
	d, err := versionpack.Load(versionpack.Options{Pack: p, Bundle: p + "d"})
	if err != nil {
		panic(err)
	}
	for _, k := range d.Reg["minecraft:custom_stat"].Keys {
		fmt.Println(k)
	}
}
