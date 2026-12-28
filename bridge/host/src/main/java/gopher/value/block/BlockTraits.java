package gopher.value.block;

import java.util.List;
import java.util.Set;

/** What is the same for all states of a block. */
public record BlockTraits(double blastResistance, double slipperiness, boolean burnable, boolean collides,
        String translationKey, String item, List<String> classes) {
    /** Classes of the game that react to a click. */
    private static final Set<String> INTERACTIVE = Set.of("AbstractBedBlock", "AbstractCauldronBlock",
            "AbstractFurnaceBlock", "AnvilBlock", "BarrelBlock", "BeaconBlock", "BedBlock", "BeehiveBlock", "BellBlock",
            "BrewingStandBlock", "ButtonBlock", "CakeBlock", "CampfireBlock", "CandleBlock", "CandleCakeBlock",
            "CartographyTableBlock", "CaveVinesBlock", "CaveVinesPlantBlock", "CeilingHangingSignBlock", "ChestBlock",
            "ChiseledBookShelfBlock", "CommandBlock", "ComparatorBlock", "ComposterBlock", "CopperGolemStatueBlock",
            "CrafterBlock", "CraftingTableBlock", "DaylightDetectorBlock", "DecoratedPotBlock", "DispenserBlock",
            "DoorBlock", "DragonEggBlock", "EnchantingTableBlock", "EnderChestBlock", "FenceBlock", "FenceGateBlock",
            "FlowerPotBlock", "GrindstoneBlock", "HopperBlock", "JigsawBlock", "JukeboxBlock", "LecternBlock",
            "LeverBlock", "LightBlock", "LoomBlock", "NoteBlock", "PumpkinBlock", "RedStoneOreBlock",
            "RedStoneWireBlock", "RedstoneWireBlock", "RepeaterBlock", "RespawnAnchorBlock", "ShelfBlock",
            "ShulkerBoxBlock", "SignBlock", "SmithingTableBlock", "StonecutterBlock", "StructureBlock",
            "SweetBerryBushBlock", "TestBlock", "TestInstanceBlock", "TntBlock", "TrapDoorBlock", "VaultBlock",
            "WallHangingSignBlock", "WeatheringCopperGolemStatueBlock");
    private static final Set<String> FALLING =
            Set.of("FallingBlock", "BrushableBlock", "PointedDripstoneBlock", "SpeleothemBlock");

    public boolean isInteractive() {
        return classes.stream().anyMatch(INTERACTIVE::contains);
    }

    public boolean falls() {
        return classes.stream().anyMatch(FALLING::contains);
    }
}
