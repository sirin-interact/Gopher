package older

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// retold are the kinds of features that have the same fields in newer files but for some that were part of the game before. Which ones and with which values is
// read from the first version that has them. The tags that 26.1 brought for some of them are not in the files of 1.21.11, so their blocks stand here:
// src/measure/old_soil.py of the oracle shows with 1.21.11 and 32 kinds of ground that these are the same.
var retold = map[string]struct {
	kind  string            // as it is called now, or nothing when it is the same
	names map[string]string // fields that have another name now
	gone  string            // fields that are left out now and had these values, as JSON
	more  string            // fields that were not there, as JSON
}{
	"minecraft:forest_rock": {kind: "minecraft:block_blob",
		more: `{"can_place_on":{"type":"minecraft:any_of","predicates":[` + soil + `,{"type":"minecraft:matching_block_tag","tag":"minecraft:base_stone_overworld"}]}}`},
	"minecraft:huge_brown_mushroom": {more: `{"can_place_on":` + mushroomSoil + `}`},
	"minecraft:huge_red_mushroom":   {more: `{"can_place_on":` + mushroomSoil + `}`},
	"minecraft:ice_spike": {kind: "minecraft:spike", more: `{"state":{"id":"minecraft:packed_ice"},"can_place_on":{"type":"minecraft:matching_blocks","blocks":"minecraft:snow_block"},
		"can_replace":{"type":"minecraft:any_of","predicates":[` + soil + `,{"type":"minecraft:matching_blocks","blocks":["minecraft:snow_block","minecraft:ice"]}]}}`},
	"minecraft:lake": {more: `{"can_place_feature":{"type":"minecraft:true"},
		"can_replace_with_air_or_fluid":{"type":"minecraft:not","predicate":{"type":"minecraft:matching_block_tag","tag":"minecraft:features_cannot_replace"}},
		"can_replace_with_barrier":{"type":"minecraft:not","predicate":{"type":"minecraft:matching_block_tag","tag":"minecraft:lava_pool_stone_cannot_replace"}}}`},
	"minecraft:root_system": {more: `{"level_test_distance":0,"max_level_deviation":0}`},
	"minecraft:pointed_dripstone": {kind: "minecraft:speleothem", more: dripstone,
		gone: `{"chance_of_directional_spread":0.7,"chance_of_spread_radius2":0.5,"chance_of_spread_radius3":0.5,"chance_of_taller_dripstone":0.2}`},
	"minecraft:large_dripstone": {kind: "minecraft:large_speleothem", gone: `{"floor_to_ceiling_search_range":30}`,
		more: `{"base_block":{"id":"minecraft:dripstone_block"},"replaceable_blocks":"#minecraft:dripstone_replaceable_blocks"}`},
	"minecraft:dripstone_cluster": {kind: "minecraft:speleothem_cluster", more: dripstone, names: map[string]string{
		"dripstone_block_layer_thickness":                             "speleothem_block_layer_thickness",
		"chance_of_dripstone_column_at_max_distance_from_center":      "chance_of_speleothem_at_max_distance_from_center",
		"max_distance_from_edge_affecting_chance_of_dripstone_column": "max_distance_from_edge_affecting_chance_of_speleothem"}},
}

const (
	soil         = `{"type":"minecraft:matching_block_tag","tag":"minecraft:dirt"}` // which had grass, podzol, mycelium, moss and mud in it
	mushroomSoil = `{"type":"minecraft:any_of","predicates":[` + soil + `,{"type":"minecraft:matching_block_tag","tag":"minecraft:mushroom_grow_block"}]}`
	dripstone    = `{"base_block":{"id":"minecraft:dripstone_block"},"replaceable_blocks":"#minecraft:dripstone_replaceable_blocks",
		"pointed_block":{"id":"minecraft:pointed_dripstone","properties":{"thickness":"tip","vertical_direction":"up","waterlogged":"false"}}}`

	// What a trunk leaves as it is, all else below it becomes dirt.
	trunkSoil = `{"type":"minecraft:not","predicate":{"type":"minecraft:matching_blocks","blocks":["minecraft:dirt","minecraft:coarse_dirt","minecraft:rooted_dirt","minecraft:mud",
		"minecraft:muddy_mangrove_roots","minecraft:moss_block","minecraft:pale_moss_block","minecraft:podzol"]}}`
)

// decode reads JSON of this package.
func decode(text string) (v map[string]any, err error) {
	in := json.NewDecoder(strings.NewReader(text))
	in.UseNumber()
	err = in.Decode(&v)
	return v, err
}

// retell gives a feature of an old kind the fields that it has now.
func retell(kind string, o object) error {
	t, ok := retold[kind]
	if !ok {
		return nil
	}
	if t.kind != "" {
		o["type"] = t.kind
	}
	for from, to := range t.names {
		if err := o.moved(from, to); err != nil {
			return err
		}
	}
	if t.gone != "" {
		gone, err := decode(t.gone)
		if err != nil {
			return err
		}
		for name, want := range gone {
			if v, ok := o[name]; ok && !reflect.DeepEqual(v, want) {
				return fmt.Errorf("%w: %s with %s %v", ErrUnsupported, kind, name, v)
			}
			delete(o, name)
		}
	}
	more, err := decode(t.more)
	if err != nil {
		return err
	}
	for name, v := range more {
		if _, ok := o[name]; !ok {
			o[name] = v
		}
	}
	return nil
}

// trunk turns what a tree of 1.21.11 says about the block below it. Without force_dirt some blocks stay.
func trunk(o object) error {
	dirt, ok := o["dirt_provider"]
	if !ok {
		return nil
	}
	delete(o, "dirt_provider")
	force, err := o.must("force_dirt")
	if err != nil {
		return err
	}
	if force != true {
		if dirt, err = decodeWith(`{"type":"minecraft:rule_based","rules":[{"if_true":`+trunkSoil+`}]}`, dirt); err != nil {
			return err
		}
	}
	o["below_trunk_provider"] = dirt
	return nil
}

// beneath turns what large trees put on the ground around them. In 1.21.11 that is a block alone, and only soil becomes it.
func beneath(o object) error {
	p, ok := o["provider"].(map[string]any)
	if !ok || p["type"] != nil {
		return nil // a provider with rules
	}
	v, err := decodeWith(`{"type":"minecraft:rule_based","rules":[{"if_true":`+soil+`}]}`, p)
	o["provider"] = v
	return err
}

// decodeWith reads a provider with one rule and has it give a block.
func decodeWith(text string, block any) (any, error) {
	v, err := decode(text)
	if err != nil {
		return nil, err
	}
	v["rules"].([]any)[0].(map[string]any)["then"] = block
	return v, nil
}

// renew turns what is written in another way in 26.3 alone. Large dripstone still has its old name there, and boxes get the size that the same numbers made then: one of
// the size 3 had 4 blocks along each side. The corals of 26.4.1 have sizes that are one more than those of 26.3.
func renew(v any) error {
	switch v := v.(type) {
	case []any:
		for _, inner := range v {
			if err := renew(inner); err != nil {
				return err
			}
		}
	case map[string]any:
		if v["type"] == "minecraft:cuboid" {
			for _, name := range [...]string{"xz_size", "y_size"} {
				size, err := oneMore(v[name])
				if err != nil {
					return err
				}
				v[name] = size
			}
		}
		if kind, _ := v["type"].(string); kind == "minecraft:large_dripstone" {
			if err := retell(kind, v); err != nil {
				return err
			}
		}
		for _, inner := range v {
			if err := renew(inner); err != nil {
				return err
			}
		}
	}
	return nil
}

// oneMore is a number or an even choice of some with one added.
func oneMore(v any) (any, error) {
	switch v := v.(type) {
	case json.Number:
		n, err := v.Int64()
		return json.Number(strconv.FormatInt(n+1, 10)), err
	case map[string]any:
		if v["type"] == "minecraft:uniform" {
			for _, end := range [...]string{"min_inclusive", "max_inclusive"} {
				n, ok := v[end].(json.Number)
				if !ok {
					return nil, fmt.Errorf("%w: a size without %s", ErrUnsupported, end)
				}
				more, err := oneMore(n)
				if err != nil {
					return nil, err
				}
				v[end] = more
			}
			return v, nil
		}
	}
	return nil, fmt.Errorf("%w: a box of the size %v", ErrUnsupported, v)
}
