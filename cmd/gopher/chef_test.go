package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestChef plays with a datapack whose loot tables, item modifiers, predicates and texts use what the game itself never does.
func TestChef(t *testing.T) { eachVersion(t, testChef) }

func testChef(t *testing.T, k *kit) {
	dir := k.folder(t, "function-permission-level=4\n")
	function, condition := `"function"`, `"condition"`
	if k.data.ID("minecraft:loot_condition_type", "minecraft:match_block") >= 0 {
		function, condition = `"type"`, `"type"`
	}
	for name, doc := range map[string]string{
		"pack.mcmeta": `{"pack":{"description":"chef","min_format":1,"max_format":999}}`,
		"data/chef/loot_table/dish.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stick","functions":[
			{` + function + `:"set_lore","lore":["one",{"score":{"name":"@s","objective":"n"}}],"mode":"append","entity":"this"},
			{` + function + `:"set_custom_data","tag":"{dish:1b}"},
			{` + function + `:"set_attributes","modifiers":[{"attribute":"armor","id":"chef:a","amount":2,"operation":"add_value","slot":"mainhand"}]},
			{` + function + `:"toggle_tooltips","toggles":{"attribute_modifiers":false}},
			{` + function + `:"set_count","count":{"type":"score","target":{"type":"fixed","name":"#dishes"},"score":"n"}},
			{` + function + `:"other:nonsense"}]}]}]}`,
		"data/chef/loot_table/head.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"player_head","functions":[{` + function + `:"fill_player_head","entity":"this"}]}]}]}`,
		"data/chef/loot_table/box.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"chest","functions":[
			{` + function + `:"set_contents","component":"container","entries":[{"type":"item","name":"bread"}]},{` + function + `:"modify_contents","component":"container","modifier":{` + function + `:"set_count","count":7}}]}]}]}`,
		"data/chef/loot_table/blocks/stone.json": `{"pools":[]}`,
		"data/chef/predicate/hungry.json":        `{` + condition + `:"entity_properties","entity":"this","predicate":{"nbt":"{SelectedItemSlot:0}","team":"red","type_specific":{"type":"player","gamemode":["creative"]}}}`,
		"data/chef/predicate/rich.json":          `{` + condition + `:"entity_scores","entity":"this","scores":{"n":{"min":5}}}`,
		"data/chef/item_modifier/name.json":      `{` + function + `:"set_name","name":{"nbt":"title","storage":"chef:menu"},"entity":"this"}`,
	} {
		file := filepath.Join(dir, "world", "datapacks", "chef", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	ask := func(command, answer string) {
		t.Helper()
		r.command(command)
		r.says(answer)
	}
	r.command("gamemode creative Alice")
	r.command("scoreboard objectives add n dummy")
	r.command("scoreboard players set Alice n 7")
	r.command("scoreboard players set #dishes n 3")
	r.command("team add red")
	ask("execute as Alice run loot give Alice loot chef:dish", "Dropped 3")
	alice.until("a dish", func() bool { return alice.carries("minecraft:stick") == 3 })
	ask("data get entity Alice Inventory[0].components", `"minecraft:custom_data": {dish: 1b}`)
	ask("data get entity Alice Inventory[0].components.minecraft:lore", `["one", "7"]`)
	ask("data get entity Alice Inventory[0].components.minecraft:tooltip_display", `minecraft:attribute_modifiers`)
	r.command("clear Alice")
	ask("execute as Alice run loot give Alice loot chef:head", "Dropped 1")
	ask("data get entity Alice Inventory[0].components.minecraft:profile", `Alice`)
	r.command("clear Alice")
	ask("execute as Alice run loot give Alice loot chef:box", "Dropped 1")
	ask("data get entity Alice Inventory[0].components.minecraft:container", `count: 7`)
	r.command("team join red Alice")
	ask("execute as Alice if predicate chef:hungry run say hungry", "hungry")
	ask("execute as Alice if predicate chef:rich run say rich", "rich")
	r.command("scoreboard players set Alice n 1")
	ask("execute as Alice unless predicate chef:rich run say poor", "poor")
	r.command(`data merge storage chef:menu {title:"Soup"}`)
	ask("execute as Alice run item modify entity Alice hotbar.0 chef:name", "Modified")
	ask("data get entity Alice Inventory[0].components.minecraft:custom_name", `Soup`)
	r.command(`tellraw Alice ["You cooked ",{"score":{"name":"#dishes","objective":"n"}}," of ",{"nbt":"title","storage":"chef:menu"}]`)
	soup := `"Soup"`
	if k.version == "1.21.11" { // later versions show the quotes of data
		soup = "Soup"
	}
	alice.hears("You cooked 3 of " + soup)
	r.command("stop")
	r.wantEnd(exitOK)
}
