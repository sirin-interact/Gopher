package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Behaviour that several classes share.
var (
	inert   = behavior{}
	plant   = behavior{stands: onGround}
	crop    = behavior{stands: cropGrows, random: randomCrop, fieldRead: checkCrop, idle: fullyGrown, fertilize: feedCrop}
	coral   = behavior{stands: onSturdy, needs: below, place: placeSoaked}
	living  = behavior{stands: onSturdy, needs: below, place: placeSoaked, placed: placedCoral, shape: shapeCoral, tick: tickCoral}
	falls   = behavior{placed: placedFalling, shape: shapeFalling, tick: tickFalling}
	pillar  = behavior{place: placeAxis}
	mounted = behavior{place: placeMounted, stands: onMount, leans: (*level).mount, removed: removedMounted, power: whenPowered, strong: strongMount}

	doorLike = behavior{
		place: placeDoor, followed: followUpper, stands: doorStands, needs: below, shape: shapeDoor, update: updateDoor, use: useDoor, gusted: gustedDoor, traits: door,
	}
	hatch     = behavior{place: placeTrapdoor, update: updateHatch, use: useDoor, gusted: gustedDoor, traits: trapdoor}
	stair     = behavior{place: placeStairs, shape: shapeStairs, traits: stairs}
	halfBlock = behavior{place: placeSlab, merges: mergeSlab, traits: slab}
	bars      = behavior{place: placeSettled, shape: shapePane, traits: pane}
	bulb      = behavior{placed: placedBulb, update: updateBulb, measure: bulbMeasure}
	rod       = behavior{place: placeRod, placed: placedRod, power: whenPowered, strong: rodStrong, tick: tickRod}
	leafy     = behavior{place: placeLeaves, shape: shapeLeaves, tick: tickLeaves, random: randomLeaves, idle: idleLeaves, traits: leaves}
	grass     = behavior{place: placeSettledSnowy, shape: shapeSnowy, random: randomGrass, idle: idleGrass, scout: scoutGrass}
	lichen    = behavior{place: placeFaces, merges: mergeFaces, stands: facesHold, needs: nowhere, shape: shapeFaces}
	cluster   = behavior{place: placeOut, stands: onWall, leans: behind}
	speleo    = behavior{place: placeSpike, shape: shapeSpike, tick: tickSpike, random: randomSpike, struck: struckSpike, traits: spike}
	flame     = behavior{stands: fireBurns, shape: shapeFire, placed: placedFire, traits: fire}
	lamp      = behavior{place: placeLantern, stands: hangsLantern, leans: lanternSide}

	hearing = behavior{
		place: placeSoaked, entity: newSensor, read: readSensor, placed: placedSensor, removed: removedSensor, tick: tickSensor, stepOn: steppedSensor,
		power: sensorPower, strong: sensorStrong, measure: sensorMeasure, hears: sensorReach,
	}
	kelpHead  = behavior{place: placeGrowing, stands: vineStands, leans: root, slow: true, shape: shapeGrowing, random: randomVine, idle: fullyGrownVine, fertilize: feedVine, grows: geom.Up, traits: submerged | waterPlant}
	kelpBody  = behavior{stands: vineStands, leans: root, slow: true, shape: shapeGrowing, fertilize: feedVine, grows: geom.Up, traits: submerged | waterPlant}
	vineHead  = behavior{place: placeGrowing, stands: vineStands, leans: root, slow: true, shape: shapeGrowing, random: randomVine, idle: fullyGrownVine, fertilize: feedVine}
	vineBody  = behavior{stands: vineStands, leans: root, slow: true, shape: shapeGrowing, fertilize: feedVine}
	tallPlant = behavior{place: placeTall, followed: followUpper, stands: tallGrows, shape: shapeTall, traits: tall}

	plate = behavior{
		stands: onSturdyOrCenter, needs: below, power: platePower, strong: plateStrong, removed: removedPlate, tick: tickPlate, inside: insidePlate,
	}
	diodeLike  = behavior{place: placeDiode, stands: onRigid, needs: below, update: updateDiode, placed: placedDiode, followed: followDiode, removed: removedDiode, power: repeaterPower, strong: repeaterPower}
	pistonLike = behavior{place: placeTowardAny, placed: placedPiston, update: updatePiston, event: eventPiston, traits: pistonBase}
	copper     = behavior{random: randomCopper, idle: idleCopper}
	infested   = behavior{dug: dugInfested, blown: blownInfested, wrecked: blownInfested}

	chestLike = behavior{place: placeChest, shape: shapeChest, event: silentEvent, tick: tickChest, traits: chest}
	oven      = behavior{place: placeToward, run: runMachine}

	standingSign = signing(behavior{place: placeRotated, stands: onSolid, needs: below, traits: sign})
	statue       = behavior{place: placeToward, use: useStatue, useWith: useStatue, measure: statueMeasure}
	wallHead     = behavior{place: placeHead, update: updateHeadPower, traits: skull | onWallForm}
	standingHead = behavior{place: placeStandingHead, update: updateHeadPower, traits: skull}
)

// with returns a copy of a behaviour that has something more.
func with(b behavior, change func(*behavior)) behavior {
	change(&b)
	return b
}

func signing(b behavior) behavior {
	b.entity, b.read, b.followed, b.use, b.useWith = newSign, readSign, followSign, useSign, useSignWith
	return b
}

func aging(b behavior) behavior {
	b.random, b.idle = copper.random, copper.idle
	return b
}

func opened(kind WindowKind) behavior { return behavior{use: opening(kind), views: true} }

func facing(place func(*level, *placing, state) (state, bool)) behavior {
	return behavior{place: place}
}

func downward(b behavior) behavior {
	b.grows = geom.Down
	return b
}

func upward(b behavior) behavior {
	b.grows = geom.Up
	return b
}

func at(b behavior, t traits) behavior {
	b.traits |= t
	return b
}

// classes says what the blocks of every class do.
var classes = map[string]behavior{
	// Plain blocks.
	"AirBlock": inert, "AmethystBlock": {struck: struckAmethyst}, "BarrierBlock": at(inert, aloof), "Block": inert, "CryingObsidianBlock": inert,
	"DropExperienceBlock": inert, "HalfTransparentBlock": inert, "HeavyCoreBlock": facing(placeSoaked), "HoneyBlock": {inside: slideDown}, "MangroveRootsBlock": facing(placeSoaked),
	"MudBlock": inert, "SlimeBlock": inert, "SoulSandBlock": {shape: shapeBubbler, placed: placedBubbler, tick: tickBubbler}, "StainedGlassBlock": inert,
	"StructureVoidBlock": inert, "TintedGlassBlock": inert, "TransparentBlock": inert, "WaterloggedTransparentBlock": inert,
	"WebBlock": inert, "SculkBlock": inert, "PowderSnowBlock": at(inert, powderSnow), "LightBlock": {use: useLight},
	"MagmaBlock":                 {shape: shapeBubbler, placed: placedBubbler, tick: tickBubbler},
	"PumpkinBlock":               {useWith: usePumpkinWith, traits: aloof},
	"CarvedPumpkinBlock":         {place: placeToward, placed: placedHead, traits: aloof},
	"RotatedPillarBlock":         pillar,
	"HayBlock":                   pillar,
	"ChainBlock":                 pillar,
	"InfestedBlock":              infested,
	"InfestedRotatedPillarBlock": with(infested, func(b *behavior) { b.place = placeAxis }),
	"GlazedTerracottaBlock":      facing(placeToward),
	"HugeMushroomBlock":          {place: placeMushroomBlock, shape: shapeMushroomBlock},
	"PoweredBlock":               {power: always, traits: powerBlock},
	"SpongeBlock":                {placed: placedSponge, update: updateSponge},
	"WetSpongeBlock":             {placed: placedWetSponge},
	"RootedDirtBlock":            {fertilize: feedRooted},
	"PotentSulfurBlock":          {place: placeVent, shape: shapeVent, entity: newVent, read: readVent, run: runVent},

	// Copper.
	"CopperBulbBlock": bulb, "WeatheringCopperBulbBlock": aging(bulb), "WeatheringCopperFullBlock": copper, "WeatheringCopperGrateBlock": copper,
	"WeatheringCopperBarsBlock": aging(bars), "WeatheringCopperChainBlock": aging(pillar), "WeatheringCopperDoorBlock": aging(doorLike),
	"WeatheringCopperSlabBlock": aging(halfBlock), "WeatheringCopperStairBlock": aging(stair), "WeatheringCopperTrapDoorBlock": aging(hatch),
	"WeatheringLanternBlock": aging(lamp), "WeatheringLightningRodBlock": aging(rod),
	"CopperGolemStatueBlock": at(statue, keepsEntity), "WeatheringCopperGolemStatueBlock": at(aging(statue), keepsEntity),

	// Shapes that depend on the neighbours.
	"DoorBlock": doorLike, "TrapDoorBlock": hatch, "StairBlock": stair, "SlabBlock": halfBlock, "IronBarsBlock": bars, "StainedGlassPaneBlock": bars,
	"FenceBlock":     {place: placeSettled, shape: shapeFence, use: useFence, traits: fence},
	"FenceGateBlock": {place: placeGate, shape: shapeGate, update: updateHatch, use: useDoor, gusted: gustedDoor, traits: gate},
	"WallBlock":      {place: placeSettled, shape: shapeWall, traits: wall},
	"LadderBlock":    {place: placeLadder, stands: onWall, leans: behind},
	"LanternBlock":   lamp,
	"EndRodBlock":    facing(placeRod),
	"ScaffoldingBlock": {
		place: placeScaffold, stands: scaffoldStands, slow: true, placed: placedScaffold, shape: shapeScaffold, tick: tickScaffold, tickRead: checkScaffold, traits: scaffold,
	},

	// Soil.
	"GrassBlock": with(grass, func(b *behavior) { b.fertilize = feedGrass }), "MyceliumBlock": grass, "SnowyBlock": {place: placeSettledSnowy, shape: shapeSnowy},
	"PathBlock":                      {place: placeOnPath, shape: shapeSoil, tick: tickSoil},
	"FarmlandBlock":                  {place: placeOnPath, shape: shapeSoil, tick: tickSoil, random: randomFarmland, idle: idleFarmland, fieldRead: checkWater, landed: landedFarmland},
	"NyliumBlock":                    {random: randomNylium, idle: idleNylium, fertilize: feedNylium, traits: nylium},
	"NetherrackBlock":                {fertilize: feedNetherrack},
	"BonemealableFeaturePlacerBlock": {fertilize: feedFeature},

	// Plants.
	"AzaleaBlock":        with(plant, func(b *behavior) { b.fertilize = feedAzalea }),
	"BushBlock":          with(plant, func(b *behavior) { b.fertilize = feedSpread }),
	"FireflyBushBlock":   with(plant, func(b *behavior) { b.fertilize = feedSpread }),
	"FlowerBlock":        plant,
	"EyeblossomBlock":    with(plant, func(b *behavior) { b.random, b.tick, b.idle = randomBlossom, tickBlossom, idleBlossom }),
	"WitherRoseBlock":    with(plant, func(b *behavior) { b.inside = insideRose }),
	"DryVegetationBlock": plant, "ShortDryGrassBlock": with(plant, func(b *behavior) { b.fertilize = feedDryGrass }),
	"TallDryGrassBlock": with(plant, func(b *behavior) { b.fertilize = feedTallDryGrass }), "NetherRootsBlock": plant, "NetherSproutsBlock": plant,
	"TallGrassBlock":         with(plant, func(b *behavior) { b.fertilize = feedTallGrass }),
	"NetherFungusBlock":      with(plant, func(b *behavior) { b.fertilize = feedMushroom }),
	"FlowerBedBlock":         {place: placePetals, merges: mergePetals, stands: onGround, fertilize: feedPetals},
	"LeafLitterBlock":        {place: placeLitter, merges: mergeLitter, stands: onSturdy},
	"ShelfMushroomBlock":     {place: placeAtWall, stands: onWall, leans: behind, fertilize: feedOne},
	"MushroomBlock":          {stands: mushroomGrows, random: randomMushroom, fertilize: feedMushroom},
	"SaplingBlock":           {stands: onGround, random: randomSapling, fertilize: feedSapling},
	"MangrovePropaguleBlock": {place: placePropagule, stands: propaguleStands, random: randomSapling, fertilize: feedSapling},
	"DoublePlantBlock":       tallPlant,
	"TallFlowerBlock":        with(tallPlant, func(b *behavior) { b.fertilize = feedTallFlower }),
	"SmallDripleafBlock":     with(tallPlant, func(b *behavior) { b.stands, b.fertilize = smallDripleafStands, feedSmallDripleaf }),
	"CropBlock":              crop,
	"CarrotBlock":            crop,
	"PotatoBlock":            crop,
	"BeetrootBlock":          with(crop, func(b *behavior) { b.random = randomBeetroot }),
	"TorchflowerCropBlock":   {stands: cropGrows, random: randomTorchflower, fieldRead: checkCrop, fertilize: feedTorchflower},
	"PitcherCropBlock":       {stands: pitcherGrows, shape: shapePitcher, random: randomPitcher, idle: idlePitcher, fertilize: feedPitcher, traits: tall},
	"NetherWartBlock":        {stands: onGround, random: randomWart, idle: fullyGrown},
	"StemBlock":              {stands: onGround, random: randomStem, fertilize: feedStem},
	"AttachedStemBlock":      {stands: onGround, shape: shapeAttachedStem},
	"CocoaBlock":             {place: placeCocoa, stands: cocoaHangs, leans: ahead, random: randomCocoa, idle: fullyGrown, fertilize: feedOne},
	"SweetBerryBushBlock":    {stands: onGround, random: randomBerries, idle: fullyGrown, use: useBerryBush, fertilize: feedBerries},
	"SugarCaneBlock":         {stands: caneStands, slow: true, random: randomCane, traits: cane},
	"CactusBlock":            {stands: cactusStands, slow: true, random: randomCactus},
	"CactusFlowerBlock":      {stands: cactusFlowerStands},
	"BambooStalkBlock":       {place: placeBamboo, stands: onGround, slow: true, shape: shapeBamboo, random: randomBamboo, fertilize: feedBamboo, traits: bamboo},
	"BambooSaplingBlock":     {stands: onGround, shape: shapeBambooSapling, random: randomBambooSapling, fertilize: feedBambooSapling, traits: bambooSapling},
	"LilyPadBlock":           {stands: lilyStands, inside: insideLily, traits: floating},
	"FrogspawnBlock":         {stands: spawnStands, placed: placedSpawn, tick: tickSpawn, traits: floating},
	"VineBlock":              {place: placeVine, merges: mergeVine, stands: vineHangs, needs: nowhere, shape: shapeVine, random: randomClimber},
	"GlowLichenBlock":        with(lichen, func(b *behavior) { b.fertilize = feedLichen }), "MultifaceBlock": lichen, "SculkVeinBlock": lichen,
	"HangingMossBlock":  {stands: mossHangs, slow: true, shape: shapeHangingMoss, fertilize: feedMoss},
	"HangingRootsBlock": {place: placeSoaked, stands: underSturdy, needs: above},
	"SporeBlossomBlock": {stands: underHold, needs: above},
	"KelpBlock":         kelpHead, "KelpPlantBlock": kelpBody,
	"TwistingVinesBlock": upward(vineHead), "TwistingVinesPlantBlock": upward(vineBody),
	"WeepingVinesBlock": downward(vineHead), "WeepingVinesPlantBlock": downward(vineBody),
	"CaveVinesBlock":      with(downward(vineHead), func(b *behavior) { b.use = usePlucked }),
	"CaveVinesPlantBlock": with(downward(vineBody), func(b *behavior) { b.use = usePlucked }),
	"SeagrassBlock":       {place: placeInWater, stands: underwaterGrows, fertilize: feedSeagrass, traits: waterPlant},
	"TallSeagrassBlock":   {place: placeTallInWater, followed: followUpper, stands: tallUnderwaterGrows, shape: shapeTall, traits: waterPlant | tall},
	"SeaPickleBlock":      {place: placePickle, merges: mergePickle, stands: pickleStands, fertilize: feedPickle},
	"BigDripleafBlock": {
		place: placeDripleaf, stands: dripleafStands, needs: below, shape: shapeDripleaf, inside: insideDripleaf, tick: tickDripleaf, update: updateDripleaf,
		fertilize: feedDripleaf, struck: struckDripleaf, traits: dripleaf,
	},
	"BigDripleafStemBlock": {stands: dripleafStemStands, needs: below | above, slow: true, fertilize: feedDripleaf, traits: dripleafStem},
	"ChorusPlantBlock":     {place: placeSettled, stands: chorusPlantStands, slow: true, shape: shapeChorus, traits: chorus},
	"ChorusFlowerBlock":    {struck: struckFlower, stands: chorusFlowerStands, needs: everyDoor &^ above, slow: true, random: randomChorus},
	"FlowerPotBlock":       {use: usePot, useWith: usePotWith, random: randomBlossom, idle: idleBlossom},
	"MossyCarpetBlock":     {place: placeMossCarpet, followed: followMossCarpet, stands: mossCarpetLies, shape: shapeMossCarpet, fertilize: feedMossCarpet},
	"CarpetBlock":          {stands: onAnything}, "WoolCarpetBlock": {stands: onAnything},
	"LeavesBlock": leafy, "TintedParticleLeavesBlock": leafy, "UntintedParticleLeavesBlock": leafy, "MangroveLeavesBlock": with(leafy, func(b *behavior) { b.fertilize = feedMangrove }),

	// Coral.
	"BaseCoralPlantBlock": coral, "BaseCoralFanBlock": coral, "CoralPlantBlock": living, "CoralFanBlock": living,
	"BaseCoralWallFanBlock": {place: placeAtWall, stands: onWall, leans: behind, traits: onWallForm},
	"CoralWallFanBlock":     {place: placeAtWall, stands: onWall, leans: behind, placed: placedCoral, shape: shapeCoral, tick: tickCoral, traits: onWallForm},
	"CoralBlock":            {placed: placedCoral, shape: shapeCoral, tick: tickCoral, tickRead: checkCoral, traits: reef},

	// Crystals and spikes.
	"AmethystClusterBlock": with(cluster, func(b *behavior) { b.struck = struckAmethyst }), "BuddingAmethystBlock": {random: randomAmethyst, struck: struckAmethyst},
	"PointedDripstoneBlock": speleo, "SulfurSpikeBlock": with(speleo, func(b *behavior) { b.random = randomSulfurSpike }),
	"IcicleBlock":     with(speleo, func(b *behavior) { b.place, b.shape, b.random = placeIcicle, shapeIcicle, randomIcicle }),
	"IceCrystalBlock": cluster,

	// Ice, snow, fire and fluids.
	"BrittleIceBlock":   {stepOn: steppedBrittle, tick: tickBrittle},
	"IceBlock":          {random: randomIce, idle: idleIce, dug: dugIce},
	"FrostedIceBlock":   {placed: placedFrost, update: updateFrost, tick: tickFrost},
	"SnowLayerBlock":    {place: placeSnow, merges: mergeSnow, stands: snowLies, random: randomSnow, idle: idleSnow, traits: snowLayer},
	"FireBlock":         with(flame, func(b *behavior) { b.tick, b.tickRead = tickFire, checkFire }),
	"SoulFireBlock":     with(flame, func(b *behavior) { b.stands, b.shape = soulFireBurns, nil }),
	"LiquidBlock":       {placed: placedFluid, update: updateFluid, shape: shapeFluid, traits: liquid},
	"BubbleColumnBlock": {stands: bubblesStand, needs: above, shape: shapeBubbles, tick: tickBubbles, traits: bubbles},
	"NetherPortalBlock": {shape: shapePortal, random: randomPortal, inside: insidePortal, traits: portal},
	"EndPortalBlock":    {inside: insideEndPortal, traits: portal}, "EndGatewayBlock": {entity: newGateway, read: readGateway, run: runGateway, inside: insideGateway, event: silentEvent, traits: portal},
	"EndPortalFrameBlock": {place: placeToward, measure: frameMeasure, traits: portalFrameBlock},

	// Falling blocks.
	"SandBlock": falls, "ColoredFallingBlock": falls,
	"ConcretePowderBlock": with(falls, func(b *behavior) {
		b.place, b.shape, b.traits = placeConcrete, shapeConcretePowder, concretePowder
	}),
	"AnvilBlock":     with(falls, func(b *behavior) { b.place, b.use, b.views, b.traits = placeRightOf, opening(Anvil), true, anvil }),
	"DragonEggBlock": with(falls, func(b *behavior) { b.use, b.attacked, b.traits = useEgg, attackEgg, dragonEgg }),
	"BrushableBlock": with(falls, func(b *behavior) { b.tick, b.entity, b.read = tickBrushable, newDusty, readDusty }),

	// Redstone.
	"RedstoneWireBlock": {
		place: placeWire, stands: wireStands, needs: below, shape: shapeWire, diagonal: shapeWireDiagonals, placed: placedWire, removed: removedWire,
		update: updateWireBlock, use: useWire, power: wirePower, strong: wirePower, traits: wire,
	},
	"RedstoneTorchBlock": {stands: onCenter, needs: below, placed: placedTorch, removed: removedTorch, update: updateTorch, tick: tickTorch, power: torchPower, strong: torchStrong},
	"RedstoneWallTorchBlock": {
		place: placeAtWall, stands: onWall, leans: behind, placed: placedTorch, removed: removedTorch, update: updateTorch, tick: tickTorch,
		power: torchPower, strong: torchStrong, traits: onWallForm,
	},
	"TorchBlock":     {stands: onCenter, needs: below},
	"WallTorchBlock": {place: placeAtWall, stands: onWall, leans: behind, traits: onWallForm},
	"RepeaterBlock":  with(diodeLike, func(b *behavior) { b.shape, b.tick, b.use, b.traits = shapeRepeater, tickRepeater, useRepeater, diode }),
	"ComparatorBlock": with(diodeLike, func(b *behavior) {
		b.tick, b.use, b.power, b.strong, b.traits = tickComparator, useComparator, comparatorPower, comparatorPower, diode|comparator
		b.entity, b.read = newSignal, readSignal
	}),
	"LeverBlock": with(mounted, func(b *behavior) { b.use, b.gusted = useLever, gustedLever }),
	"ButtonBlock": with(mounted, func(b *behavior) {
		b.use, b.tick, b.inside, b.struck, b.gusted = useButton, tickButton, insideButton, struckButton, gustedButton
	}),
	"PressurePlateBlock": plate, "WeightedPressurePlateBlock": plate,
	"RedstoneLampBlock": {place: placeLamp, update: updateLamp, tick: tickLamp},
	"ObserverBlock": {
		place: placeAheadAny, shape: shapeObserver, tick: tickObserver, placed: placedObserver, removed: removedObserver,
		power: observerPower, strong: observerPower, traits: observer,
	},
	"TargetBlock":           {placed: placedTarget, power: targetPower, struck: struckTarget, tick: tickTarget},
	"DaylightDetectorBlock": {use: useDaylight, power: daylightPower, run: runDaylight},
	"LightningRodBlock":     rod,
	"TripWireBlock":         {place: placeTripwire, shape: shapeString, placed: placedString, removed: removedString, tick: tickString, inside: insideString, traits: tripwire},
	"TripWireHookBlock":     {place: placeHook, followed: followHook, stands: onWall, leans: behind, tick: tickHook, removed: removedHook, power: whenPowered, strong: hookStrong, traits: tripwireHook},
	"NoteBlock":             {place: placeNoteBlock, shape: shapeNoteBlock, update: updateNote, use: useNote, attacked: attackNote, event: eventNote},
	"TntBlock":              {placed: placedTnt, update: updateTnt, useWith: useTntWith, struck: struckTnt, dug: dugTnt, blown: blownTnt, traits: explosive},
	"RailBlock":             {place: placeRail, placed: placedRail, removed: removedRail, update: updateRail, stands: onRigid, needs: nowhere, traits: rail},
	"PoweredRailBlock":      {place: placeRail, placed: placedRail, removed: removedRail, update: updateRail, runs: runPoweredRail, stands: onRigid, needs: nowhere, traits: rail | straightRail},
	"DetectorRailBlock":     {place: placeRail, placed: placedRail, removed: removedRail, update: updateRail, tick: tickDetector, measure: cartMeasure, inside: insideDetector, power: whenPowered, strong: railStrong, stands: onRigid, needs: nowhere, traits: rail | straightRail},
	"PistonBaseBlock":       pistonLike,
	"PistonHeadBlock":       {stands: pistonHeadStands, leans: behind, shape: shapeHead, removed: removedHead, update: updateHead, traits: pistonHead},
	"MovingPistonBlock":     {entity: newMoving, read: readMoving, run: runMovingPiston, traits: movingPiston},
	"RedStoneOreBlock":      {attacked: attackOre, stepOn: steppedOre, use: useOre, random: randomOre, idle: idleUnlit},
	"BellBlock":             {place: placeBell, stands: holdsBell, leans: bellSide, shape: shapeBell, update: updateBell, use: useBell, struck: struckBell, gusted: gustedBell, event: silentEvent},

	// Things to use.
	"CraftingTableBlock":    opened(Crafting),
	"CartographyTableBlock": opened(Cartography),
	"SmithingTableBlock":    opened(Smithing),
	"StonecutterBlock":      {place: placeToward, use: opening(Stonecutting), views: true},
	"LoomBlock":             {place: placeToward, use: opening(Loom), views: true},
	"GrindstoneBlock":       {place: placeMounted, use: opening(Grindstone), views: true},
	"EnchantingTableBlock":  opened(Enchanting),
	"BedBlock":              {place: placeBed, followed: followBed, shape: shapeBed, use: useBed, traits: bed},
	"StrawBedBlock":         {place: placeBed, followed: followBed, shape: shapeBed, use: useStrawBed, traits: bed},
	"RespawnAnchorBlock":    {use: useAnchor, useWith: useAnchorWith, measure: anchorMeasure, traits: anchor},
	"CakeBlock":             {stands: onSolid, needs: below, use: useCake, useWith: useCakeWith, measure: cakeMeasure},
	"CandleBlock":           {place: placeCandle, merges: mergeCandle, stands: onCenter, needs: nowhere, use: useCandle, struck: struckCandle, gusted: gustedCandle, traits: burnable},
	"CandleCakeBlock":       {stands: onSolid, needs: below, use: useCandleCake, struck: struckCandle, gusted: gustedCandle, measure: cakeMeasure, traits: burnable},
	"CampfireBlock": {
		place: placeCampfire, shape: shapeCampfire, struck: struckCandle, useWith: useCampfireWith, entity: newGrill, read: readGrill, run: runCampfire,
		emptied: spillGrill, traits: burnable | campfire,
	},
	"ComposterBlock":       {use: useComposter, useWith: useComposterWith, tick: tickComposter, placed: placedComposter, measure: composterMeasure, traits: composter},
	"CauldronBlock":        {useWith: useCauldronWith, tick: tickCauldron, measure: cauldronMeasure},
	"LayeredCauldronBlock": {useWith: useCauldronWith, tick: tickCauldron, inside: insideCauldron, measure: cauldronMeasure},
	"LavaCauldronBlock":    {useWith: useCauldronWith, inside: insideCauldron, measure: cauldronMeasure},
	// Containers.
	"ChestBlock":                 storing("ChestBlock", chestLike),
	"CopperChestBlock":           storing("CopperChestBlock", at(chestLike, copperChest|keepsEntity)),
	"WeatheringCopperChestBlock": storing("WeatheringCopperChestBlock", at(aging(chestLike), copperChest|keepsEntity)),
	"TrappedChestBlock":          storing("TrappedChestBlock", with(chestLike, func(b *behavior) { b.power, b.strong, b.stores = trappedPower, trappedStrong, true })),
	"EnderChestBlock":            {place: placeToward, use: useEnderChest, event: silentEvent},
	"BarrelBlock":                storing("BarrelBlock", facing(placeTowardAny)),
	"ShulkerBoxBlock":            storing("ShulkerBoxBlock", behavior{place: placeOut, use: openShulker, views: true, emptied: keepContent, event: silentEvent, traits: shulkerBox}),
	"FurnaceBlock":               storing("FurnaceBlock", oven), "BlastFurnaceBlock": storing("BlastFurnaceBlock", oven), "SmokerBlock": storing("SmokerBlock", oven),
	"BrewingStandBlock": storing("BrewingStandBlock", behavior{run: runMachine}),
	"DispenserBlock":    storing("DispenserBlock", behavior{place: placeTowardAny, update: updateDispenser, tick: tickDispenser}),
	"DropperBlock":      storing("DropperBlock", behavior{place: placeTowardAny, update: updateDispenser, tick: tickDropper}),
	"HopperBlock":       storing("HopperBlock", behavior{place: placeHopper, placed: placedHopper, update: updateHopper, run: runHopper, inside: insideHopper, traits: hopper}),

	"ChiseledBookShelfBlock": storing("ChiseledBookShelfBlock", behavior{
		place: placeToward, use: useBooks, useWith: useBooks, stored: storedBook, measure: booksMeasure, cabinet: bookcase,
	}),
	"DecoratedPotBlock": storing("DecoratedPotBlock", behavior{place: placeAhead, use: usePotted, useWith: usePotted, struck: struckPot, event: silentEvent, cabinet: pottery}),
	"ShelfBlock": storing("ShelfBlock", behavior{
		place: placeToward, use: useShelf, useWith: useShelf, update: updateShelf, removed: removedShelf, stored: storedShown, measure: shelfMeasure, backed: true, cabinet: ledge,
	}),
	"CrafterBlock": storing("CrafterBlock", behavior{
		place: placeCrafter, followed: followCrafter, update: updateCrafter, tick: tickCrafter, run: runCrafter, measure: gauge,
	}),
	"JukeboxBlock": storing("JukeboxBlock", behavior{
		place: placeJukebox, shape: shapeJukebox, update: updateJukebox, use: useJukebox, useWith: useJukeboxWith, run: runJukebox, power: jukeboxPower, stores: true, measure: gauge, emptied: spillJukebox, stored: storedRecord,
	}),
	"LecternBlock": storing("LecternBlock", behavior{
		place: placeToward, use: useLectern, views: true, useWith: useLecternWith, stored: storedPage, tick: tickLectern, removed: removedPlate, emptied: spillLectern,
		power: whenPowered, strong: plateStrong, measure: lecternMeasure,
	}),

	// Blocks that do something of their own, most of them with a block entity. Test blocks are only placed and kept.
	"BeaconBlock":  {use: opening(Beacon), views: true, entity: newBeacon, read: readBeacon, run: runBeacon, removed: removedBeacon},
	"ConduitBlock": {place: placeSoaked, entity: newConduit, read: readConduit, run: runConduit},
	"SpawnerBlock": {entity: newCage, read: readCage, run: runCage, useWith: useCageWith, event: silentEvent}, "TrialSpawnerBlock": {entity: newTrial, read: readTrial, run: runTrial, useWith: useTrialWith},
	"VaultBlock": {place: placeToward, entity: newVault, read: readVault, run: runVault, useWith: useVaultWith, emptied: spillVault}, "StructureBlock": {update: updateStructure},
	"CommandBlock": {
		place: placeTowardAny, followed: followCommand, entity: newCommand, read: readCommand, update: updateCommand, tick: tickCommand, measure: commandMeasure,
		use: useCommand, traits: keepsEntity,
	},
	"TestBlock": inert, "TestInstanceBlock": inert,
	"JigsawBlock": facing(placeJigsaw), "CreakingHeartBlock": {
		place: placeHeart, placed: placedHeart, shape: shapeHeart, tick: tickHeart, entity: newHeart, read: readHeart, run: runHeart, measure: heartMeasure, dug: dugHeart,
	},
	"SculkCatalystBlock": {entity: newCatalyst, read: readCatalyst, tick: tickCatalyst, hears: sensorReach}, "SculkSensorBlock": hearing,
	"CalibratedSculkSensorBlock": with(hearing, func(b *behavior) { b.place, b.hears = placeAhead, calibratedReach }),
	"SculkShriekerBlock":         {place: placeSoaked, entity: newShrieker, read: readShrieker, tick: tickShrieker, stepOn: steppedShrieker, dug: dugShrieker, hears: sensorReach},
	"DriedGhastBlock":            {place: placeToward, followed: followGhast, random: randomGhast, tick: tickGhast},
	"SnifferEggBlock":            {placed: placedSniffer, tick: tickSniffer},

	"BeehiveBlock":   {place: placeToward, useWith: useHiveWith, measure: hiveMeasure, update: updateHive, run: runHive, dug: dugHive, blown: blownHive, traits: hive},
	"TurtleEggBlock": {place: placeEggs, merges: mergeEggs, placed: placedEggs, random: randomEggs, stepOn: steppedEggs, landed: landedEggs, dug: dugEggs},

	// Signs, banners and heads.
	"StandingSignBlock": standingSign, "BannerBlock": {place: placeRotated, stands: onSolid, needs: below},
	"WallSignBlock":           signing(behavior{place: placeAtWall, stands: onSolidWall, leans: behind, traits: sign | onWallForm}),
	"CeilingHangingSignBlock": signing(behavior{place: placeHangingSign, stands: underHold, needs: above, traits: sign | ceilingForm}),
	"WallHangingSignBlock":    signing(behavior{place: placeWallHangingSign, traits: sign | onWallForm}),
	"WallBannerBlock":         {place: placeAtWall, stands: onSolidWall, leans: behind, traits: onWallForm},
	"SkullBlock":              standingHead, "PlayerHeadBlock": standingHead, "WitherSkullBlock": standingHead,
	"WallSkullBlock": wallHead, "PlayerWallHeadBlock": wallHead, "PiglinWallSkullBlock": wallHead, "WitherWallSkullBlock": wallHead,
}
