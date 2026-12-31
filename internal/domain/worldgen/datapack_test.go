package worldgen

import (
	"math"
	"testing"
)

func testDatapackFiles() MapFiles {
	return MapFiles{
		"data/minecraft/worldgen/noise/continentalness.json": []byte(`{
			"firstOctave": -9,
			"amplitudes": [1.0, 1.0, 2.0, 2.0, 2.0, 1.0, 1.0, 1.0, 1.0]
		}`),
		"data/minecraft/worldgen/noise/erosion.json": []byte(`{
			"firstOctave": -9,
			"amplitudes": [1.0, 1.0, 0.0, 1.0, 1.0]
		}`),
		"data/minecraft/worldgen/noise/temperature.json": []byte(`{
			"firstOctave": -10,
			"amplitudes": [1.5, 0.0, 1.0, 0.0, 0.0, 0.0]
		}`),
		"data/minecraft/worldgen/noise/vegetation.json": []byte(`{
			"firstOctave": -8,
			"amplitudes": [1.0, 1.0, 0.0, 0.0, 0.0, 0.0]
		}`),
		"data/minecraft/worldgen/noise/ridge.json": []byte(`{
			"firstOctave": -7,
			"amplitudes": [1.0, 2.0, 1.0, 0.0, 0.0, 0.0]
		}`),
		"data/minecraft/worldgen/noise/jagged.json": []byte(`{
			"firstOctave": -6,
			"amplitudes": [1.0, 1.0, 1.0, 1.0]
		}`),
		"data/minecraft/worldgen/noise/offset.json": []byte(`{
			"firstOctave": -3,
			"amplitudes": [1.0, 1.0, 1.0, 0.0]
		}`),
		"data/minecraft/worldgen/density_function/shift_x.json": []byte(`{
			"type": "minecraft:flat_cache",
			"argument": {
				"type": "minecraft:cache_2d",
				"argument": {
					"type": "minecraft:shift_a",
					"argument": "minecraft:offset"
				}
			}
		}`),
		"data/minecraft/worldgen/density_function/shift_z.json": []byte(`{
			"type": "minecraft:flat_cache",
			"argument": {
				"type": "minecraft:cache_2d",
				"argument": {
					"type": "minecraft:shift_b",
					"argument": "minecraft:offset"
				}
			}
		}`),
		"data/minecraft/worldgen/density_function/overworld/continents.json": []byte(`{
			"type": "minecraft:flat_cache",
			"argument": {
				"type": "minecraft:shifted_noise",
				"noise": "minecraft:continentalness",
				"shift_x": "minecraft:shift_x",
				"shift_y": 0.0,
				"shift_z": "minecraft:shift_z",
				"xz_scale": 0.25,
				"y_scale": 0.0
			}
		}`),
		"data/minecraft/worldgen/density_function/overworld/erosion.json": []byte(`{
			"type": "minecraft:flat_cache",
			"argument": {
				"type": "minecraft:shifted_noise",
				"noise": "minecraft:erosion",
				"shift_x": "minecraft:shift_x",
				"shift_y": 0.0,
				"shift_z": "minecraft:shift_z",
				"xz_scale": 0.25,
				"y_scale": 0.0
			}
		}`),
		"data/minecraft/worldgen/density_function/overworld/offset.json": []byte(`{
			"type": "minecraft:flat_cache",
			"argument": {
				"type": "minecraft:spline",
				"spline": {
					"coordinate": "minecraft:overworld/continents",
					"points": [
						{"location": -0.8, "derivative": 0.0, "value": -0.5},
						{
							"location": 0.0,
							"derivative": 0.5,
							"value": {
								"coordinate": "minecraft:overworld/erosion",
								"points": [
									{"location": -0.6, "derivative": 0.0, "value": 0.4},
									{"location": 0.6, "derivative": 0.0, "value": 0.05}
								]
							}
						},
						{"location": 0.8, "derivative": 0.0, "value": 0.75}
					]
				}
			}
		}`),
		"data/minecraft/worldgen/noise_settings/overworld.json": []byte(`{
			"sea_level": 63,
			"default_block": {"Name": "minecraft:stone"},
			"default_fluid": {"Name": "minecraft:water", "Properties": {"level": "0"}},
			"noise": {
				"min_y": -64,
				"height": 384,
				"size_horizontal": 1,
				"size_vertical": 2
			},
			"noise_router": {
				"temperature": {
					"type": "minecraft:noise",
					"noise": "minecraft:temperature",
					"xz_scale": 0.25,
					"y_scale": 0.0
				},
				"vegetation": {
					"type": "minecraft:noise",
					"noise": "minecraft:vegetation",
					"xz_scale": 0.25,
					"y_scale": 0.0
				},
				"continents": "minecraft:overworld/continents",
				"erosion": "minecraft:overworld/erosion",
				"ridges": {
					"type": "minecraft:noise",
					"noise": "minecraft:ridge",
					"xz_scale": 0.25,
					"y_scale": 0.0
				},
				"depth": {
					"type": "minecraft:add",
					"argument1": {
						"type": "minecraft:y_clamped_gradient",
						"from_y": -64,
						"to_y": 320,
						"from_value": 1.5,
						"to_value": -1.5
					},
					"argument2": "minecraft:overworld/offset"
				},
				"final_density": {
					"type": "minecraft:clamp",
					"min": -64.0,
					"max": 64.0,
					"input": {
						"type": "minecraft:squeeze",
						"argument": {
							"type": "minecraft:interpolated",
							"argument": {
								"type": "minecraft:add",
								"argument1": {
									"type": "minecraft:add",
									"argument1": {
										"type": "minecraft:y_clamped_gradient",
										"from_y": -64,
										"to_y": 320,
										"from_value": 1.5,
										"to_value": -1.5
									},
									"argument2": "minecraft:overworld/offset"
								},
								"argument2": {
									"type": "minecraft:mul",
									"argument1": 0.35,
									"argument2": {
										"type": "minecraft:weird_scaled_sampler",
										"input": {
											"type": "minecraft:noise",
											"noise": "minecraft:jagged",
											"xz_scale": 0.25,
											"y_scale": 0.25
										},
										"noise": "minecraft:jagged",
										"rarity_value_mapper": "type_1"
									}
								}
							}
						}
					}
				}
			}
		}`),
	}
}

func TestDatapackLoaderAndCompilation(t *testing.T) {
	loader := NewDatapackLoader(testDatapackFiles())
	router, err := loader.LoadNoiseSettings("minecraft:overworld", 123456)
	if err != nil {
		t.Fatalf("LoadNoiseSettings failed: %v", err)
	}
	if router.Settings.SeaLevel != 63 || router.Settings.Noise.MinY != -64 || router.Settings.Noise.Height != 384 {
		t.Fatalf("unexpected settings: %+v", router.Settings)
	}
	if router.FinalDensity == nil || router.Continents == nil || router.Temperature == nil {
		t.Fatal("expected compiled FinalDensity, Continents, Temperature programs")
	}
	if router.FinalDensity.NumOps2D() == 0 || router.FinalDensity.NumOps3D() == 0 {
		t.Fatalf("expected 2D+3D hoisted ops, got 2D=%d 3D=%d",
			router.FinalDensity.NumOps2D(), router.FinalDensity.NumOps3D())
	}

	sc := NewDensityScratch(router.FinalDensity, 49)
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, 49)
	sc.EvalColumn(router.FinalDensity, 64, -128, ys, out)

	for i, y := range ys {
		want := sc.EvalPoint(router.FinalDensity, 64, y, -128)
		if math.Abs(out[i]-want) > 1e-11 {
			t.Fatalf("datapack EvalColumn mismatch at y=%v: got %v, want %v", y, out[i], want)
		}
	}

	if a := testing.AllocsPerRun(200, func() { sc.EvalColumn(router.FinalDensity, 64, -128, ys, out) }); a != 0 {
		t.Fatalf("datapack EvalColumn allocated %.1f allocs/run", a)
	}
}

func TestDatapackCycleDetection(t *testing.T) {
	files := MapFiles{
		"data/minecraft/worldgen/density_function/a.json": []byte(`{"type":"minecraft:abs","argument":"minecraft:b"}`),
		"data/minecraft/worldgen/density_function/b.json": []byte(`{"type":"minecraft:abs","argument":"minecraft:a"}`),
	}
	loader := NewDatapackLoader(files)
	if _, err := loader.ParseDensityJSON([]byte(`"minecraft:a"`)); err == nil {
		t.Fatal("expected cycle error, got nil")
	}
}

func TestDatapackAuditRegressions(t *testing.T) {
	files := testDatapackFiles()
	files["data/minecraft/worldgen/noise_settings/blended.json"] = []byte(`{
		"sea_level": 63,
		"noise": {"min_y": -64, "height": 384, "size_horizontal": 1, "size_vertical": 2},
		"noise_router": {
			"final_density": {
				"type": "minecraft:old_blended_noise",
				"xz_scale": 0.25, "y_scale": 0.125, "xz_factor": 80, "y_factor": 160, "smear_scale_multiplier": 8
			}
		}
	}`)
	loader := NewDatapackLoader(files)
	// shift_a vs shift_b MUST differ (swapped axes)
	sa, err := loader.ParseDensityJSON([]byte(`{"type":"minecraft:shift_a","argument":"minecraft:offset"}`))
	if err != nil {
		t.Fatal(err)
	}
	sb, err := loader.ParseDensityJSON([]byte(`{"type":"minecraft:shift_b","argument":"minecraft:offset"}`))
	if err != nil {
		t.Fatal(err)
	}
	noises := testNoiseMap(42)
	noises["minecraft:offset"] = noises["shift"]
	pa, _ := CompileDensity(sa, noises)
	pb, _ := CompileDensity(sb, noises)
	va := NewDensityScratch(pa, 4).EvalPoint(pa, 100, 0, -250)
	vb := NewDensityScratch(pb, 4).EvalPoint(pb, 100, 0, -250)
	if va == vb {
		t.Fatalf("shift_a and shift_b returned identical values (%v); axes not swapped", va)
	}

	// old_blended_noise without explicit noise field MUST evaluate non-zero
	router, err := loader.LoadNoiseSettings("minecraft:blended", 42)
	if err != nil {
		t.Fatal(err)
	}
	sc := NewDensityScratch(router.FinalDensity, 8)
	nonZero := false
	for x := 0.0; x < 500; x += 50 {
		if sc.EvalPoint(router.FinalDensity, x, 32, -x) != 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("old_blended_noise evaluated to 0 everywhere")
	}

	// JSON null MUST be rejected
	if _, err := loader.ParseDensityJSON([]byte(`null`)); err == nil {
		t.Fatal("expected error for JSON null density function")
	}
}
