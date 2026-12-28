package main

import (
	"fmt"
	"os"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
)

func main() {
	for _, v := range os.Args[1:] {
		p := "D:/Gopher/dev/constants/packs/" + v + ".gvp"
		d, err := versionpack.Load(versionpack.Options{Pack: p, Bundle: p + "d"})
		if err != nil {
			fmt.Println(err)
			continue
		}
		t := d.Reg["minecraft:dimension_type"]
		for i, k := range t.Keys {
			fmt.Println(v, k, t.Values[i])
		}
	}
}
