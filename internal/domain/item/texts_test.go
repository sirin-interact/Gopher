package item_test

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestLongTextsAreCut(t *testing.T) {
	load := func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}
	limits := item.TextLimits{Author: 3, Page: 6, Title: 4, Name: 5, Line: 2}
	long := strings.Repeat("k", 300)
	chest := `"minecraft:block_entity_data":{id:"minecraft:chest",Items:[{id:"minecraft:stone",components:{custom_name:`
	itemtest.EachPack(t, load, func(t *testing.T, d *registry.Data) {
		c, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		of := func(components string) string {
			return `{id:"minecraft:stone",count:1,components:{` + components + `}}`
		}
		for source, want := range map[string]string{
			`"minecraft:custom_name":"12345"`:                                                                                 "",
			`"minecraft:custom_name":"123456"`:                                                                                `"minecraft:custom_name":"12345"`,
			`"minecraft:custom_name":"1234😀"`:                                                                                 `"minecraft:custom_name":"1234"`,
			`"minecraft:item_name":"漢漢漢漢漢漢"`:                                                                                  `"minecraft:item_name":"漢漢漢漢漢"`,
			`"minecraft:custom_name":{text:"123",color:"red",extra:["4",{text:"567",bold:1b},"8"]}`:                           `"minecraft:custom_name":{text:"123",color:"red",extra:["4",{text:"5",bold:1b}]}`,
			`"minecraft:custom_name":{translate:"block.minecraft.stone"}`:                                                     "",
			`"minecraft:custom_name":{translate:"` + long + `"}`:                                                              `"minecraft:custom_name":{translate:"kkkkk"}`,
			`"minecraft:custom_name":{translate:"a.b",with:["1234",{text:"567"},"8"]}`:                                        `"minecraft:custom_name":{translate:"a.b",with:["12","",""]}`,
			`"minecraft:custom_name":{text:"",extra:[{translate:"a.b"},{keybind:"key.jump"},{translate:"c.d"},"x"]}`:          `"minecraft:custom_name":{text:"",extra:[{translate:"a.b"},{keybind:"key.jump"},{translate:""}]}`,
			`"minecraft:custom_name":{score:{name:"Alice",objective:"kills"}}`:                                                "",
			`"minecraft:custom_name":["1",{score:{name:"` + long + `",objective:"a"},bold:1b},"2"]`:                           `"minecraft:custom_name":["1",{text:"",bold:1b}]`,
			chest + `{translate:"a",with:"1234567"}}}]}`:                                                                      chest + `{translate:"a",with:"1234"}}}]}`,
			chest + `{translate:"a",with:{text:"1234567"}}}}]}`:                                                               chest + `{translate:"a",with:{text:"1234"}}}}]}`,
			`"minecraft:lore":["ab","abc",{text:"abc",italic:0b}]`:                                                            `"minecraft:lore":["ab","ab",{text:"ab",italic:0b}]`,
			`"minecraft:writable_book_content":{pages:[{raw:"1234567",filtered:"123456"},{raw:"x"}]}`:                         `"minecraft:writable_book_content":{pages:[{raw:"123456",filtered:"123456"},{raw:"x"}]}`,
			`"minecraft:written_book_content":{title:{raw:"Title"},author:"Alice",pages:[{raw:{text:"123",extra:["4567"]}}]}`: `"minecraft:written_book_content":{title:{raw:"Titl"},author:"Ali",pages:[{raw:{text:"123",extra:["456"]}}]}`,
			`"minecraft:container":[{slot:3,item:{id:"minecraft:stone",count:2,components:{"minecraft:lore":["abc"]}}}]`:      `"minecraft:container":[{slot:3,item:{id:"minecraft:stone",count:2,components:{"minecraft:lore":["ab"]}}}]`,
			`"minecraft:bundle_contents":[{id:"minecraft:bundle",count:1,components:{"minecraft:bundle_contents":[{id:"minecraft:stone",count:1,components:{"minecraft:custom_name":"123456"}}]}}]`: `"minecraft:bundle_contents":[{id:"minecraft:bundle",count:1,components:{"minecraft:bundle_contents":[{id:"minecraft:stone",count:1,components:{"minecraft:custom_name":"12345"}}]}}]`,
			`"minecraft:block_entity_data":{id:"minecraft:chest",Items:[{Slot:0b,id:"minecraft:stone",count:1,components:{"minecraft:custom_name":"123456"}}]}`:                                     `"minecraft:block_entity_data":{id:"minecraft:chest",Items:[{Slot:0b,id:"minecraft:stone",count:1,components:{"minecraft:custom_name":"12345"}}]}`,
			`"minecraft:custom_data":{lore:["abcdef"]}`: "",
		} {
			if want == "" {
				want = source
			}
			before := savedStack(t, c, of(source))
			kept := nbt.Format(c.Encode(before))
			got := c.Shorten(before, limits)
			if !item.Equal(got, savedStack(t, c, of(want))) {
				t.Errorf("%s becomes %s, want %s", source, nbt.Format(c.Encode(got)), want)
			}
			if after := nbt.Format(c.Encode(before)); after != kept {
				t.Errorf("%s was changed itself, to %s", kept, after)
			}
			if usual := c.Shorten(before, item.TextLimits{}); usual.Patch != before.Patch {
				t.Errorf("%s is too long without a limit: %s", source, nbt.Format(c.Encode(usual)))
			}
		}
		huge := savedStack(t, c, of(`"minecraft:lore":["`+strings.Repeat("x", 9000)+`"]`))
		if lore, _ := c.Get(c.Shorten(huge, item.TextLimits{}), c.Types.Lore); len(nbt.Format(lore)) != 8192+len(`[""]`) {
			t.Errorf("a line of 9000 characters keeps %d", len(nbt.Format(lore)))
		}
		word := strings.Repeat("x", 256)
		for _, part := range []string{`{translate:"` + word + `"}`, `{keybind:"` + word + `"}`, `{score:{name:"` + word + `",objective:""}}`, `{translate:"",fallback:"` + word + `"}`} {
			parts := "[" + strings.Repeat(part+",", 999) + part + "]"
			for _, name := range []string{`{text:"",extra:` + parts + `}`, `{translate:"%s",with:` + parts + `}`} {
				cut := c.Shorten(savedStack(t, c, of(`"minecraft:custom_name":`+name)), item.TextLimits{})
				if n := strings.Count(nbt.Format(c.Encode(cut)), "x"); n < 8192-256 || n >= 8192+256 {
					t.Errorf("a name of 1000 times %.12s... keeps %d characters", part, n)
				}
			}
		}
	})
}
