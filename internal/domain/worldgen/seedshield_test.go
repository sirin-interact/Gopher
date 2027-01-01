package worldgen

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
	"math/bits"
	"testing"
)

func TestSeedShieldDefaultEnabledAndDomainIsolation(t *testing.T) {
	// Zero-value SeedShieldConfig MUST be enabled by default!
	var defCfg SeedShieldConfig
	if !defCfg.Enabled() {
		t.Fatal("SeedShieldConfig must be enabled by default")
	}

	sh := NewSeedShield(123456789, defCfg)
	if !sh.Enabled() {
		t.Fatal("SeedShield must be enabled by default")
	}

	// All domains MUST yield distinct, unlinkable 64-bit seeds and differ from raw worldSeed
	domains := []SeedDomain{
		DomainTerrain, DomainBiome, DomainBedrock, DomainCarver,
		DomainOre, DomainTree, DomainFlora, DomainNether,
		DomainEnd, DomainSlimeChunk, DomainClientHash,
	}
	seen := make(map[int64]SeedDomain, len(domains))
	for _, d := range domains {
		sub := sh.DeriveSeed64(d)
		if sub == 123456789 {
			t.Fatalf("domain %s leaked raw worldSeed", d)
		}
		if prev, dup := seen[sub]; dup {
			t.Fatalf("domain collision between %s and %s: %x", prev, d, sub)
		}
		seen[sub] = d
	}

	// Pepper MUST completely change derived seeds (avalanche check)
	shPepper := NewSeedShield(123456789, SeedShieldConfig{Pepper: []byte("server-secret-pepper-2026")})
	diffBits := bits.OnesCount64(uint64(sh.DeriveSeed64(DomainTerrain) ^ shPepper.DeriveSeed64(DomainTerrain)))
	if diffBits < 16 || diffBits > 48 {
		t.Fatalf("weak pepper avalanche: %d differing bits", diffBits)
	}

	// Disabled mode MUST fall back to raw worldSeed & vanilla BlockPosHash
	off := NewSeedShield(123456789, SeedShieldConfig{Disable: true})
	if off.Enabled() {
		t.Fatal("expected disabled SeedShield")
	}
	if off.DeriveSeed64(DomainTerrain) != 123456789 {
		t.Fatalf("disabled DeriveSeed64 got %d, want raw seed", off.DeriveSeed64(DomainTerrain))
	}
	if off.BedrockHash(10, -63, -20) != uint64(BlockPosHash(10, -63, -20)) {
		t.Fatal("disabled BedrockHash must match vanilla BlockPosHash")
	}
	if sh.BedrockHash(10, -63, -20) == uint64(BlockPosHash(10, -63, -20)) {
		t.Fatal("enabled BedrockHash must NOT match vanilla BlockPosHash")
	}
	if sh.ClientHashedSeed() == off.ClientHashedSeed() {
		t.Fatal("enabled ClientHashedSeed must differ from vanilla SHA-256(worldSeed)")
	}
}

func TestSeedShieldSlimeChunkDensityAndZeroAllocs(t *testing.T) {
	sh := NewSeedShield(987654321, SeedShieldConfig{})
	off := NewSeedShield(987654321, SeedShieldConfig{Disable: true})

	// Check ~10% slime chunk distribution over 10,000 chunks
	slimesOn, slimesOff, same := 0, 0, 0
	for cx := int32(-50); cx < 50; cx++ {
		for cz := int32(-50); cz < 50; cz++ {
			a := sh.IsSlimeChunk(cx, cz)
			b := off.IsSlimeChunk(cx, cz)
			if a {
				slimesOn++
			}
			if b {
				slimesOff++
			}
			if a && b {
				same++
			}
		}
	}
	// Expected ~1000 (+/- 120), overlap ~100 (independent 10%*10% = 1%)
	if slimesOn < 850 || slimesOn > 1150 {
		t.Fatalf("shielded slime chunk count out of expected ~10%% range: %d/10000", slimesOn)
	}
	if same > 200 {
		t.Fatalf("shielded slime chunks correlated too closely with vanilla: %d overlap", same)
	}

	// Zero-alloc check on all hot paths
	allocs := testing.AllocsPerRun(500, func() {
		_ = sh.DeriveSeed64(DomainOre)
		_ = sh.DeriveXoroshiro(DomainCarver)
		_ = sh.BedrockHash(12, -62, -45)
		_ = sh.ChunkRNG(DomainTree, 7, -9)
		_ = sh.IsSlimeChunk(7, -9)
		_ = sh.ClientHashedSeed()
	})
	if allocs != 0 {
		t.Fatalf("SeedShield hot paths allocated %.1f allocs/run, want 0", allocs)
	}
}

func BenchmarkSeedShieldBedrockHash(b *testing.B) {
	sh := NewSeedShield(42, SeedShieldConfig{})
	var sink uint64
	b.ReportAllocs()
	for b.Loop() {
		sink ^= sh.BedrockHash(12, -63, -45)
	}
	_ = sink
}

func BenchmarkSeedShieldIsSlimeChunk(b *testing.B) {
	sh := NewSeedShield(42, SeedShieldConfig{})
	var sink bool
	b.ReportAllocs()
	for b.Loop() {
		sink = sh.IsSlimeChunk(12, -45)
	}
	_ = sink
}

func TestSeedShieldVanillaSlimeWraparoundAndDisabledDomains(t *testing.T) {
	off := NewSeedShield(123456789, SeedShieldConfig{Disable: true})

	// Disabled ChunkRNG MUST still separate domains (carver != ore != tree)
	rOre := off.ChunkRNG(DomainOre, 3, -5)
	rTree := off.ChunkRNG(DomainTree, 3, -5)
	if rOre == rTree {
		t.Fatal("disabled ChunkRNG returned identical streams for DomainOre and DomainTree")
	}

	// Verify exact Java int32 wraparound at |cx| >= 21
	for _, pt := range [][2]int32{{25, 0}, {-100, 50}, {5000, -6000}, {46341, 46341}} {
		cx, cz := pt[0], pt[1]
		wantSeed := (int64(123456789) +
			int64(int32(cx*cx*0x4c1906)) +
			int64(int32(cx*0x5ac0db)) +
			int64(int32(cz*cz))*0x4307a7 +
			int64(int32(cz*0x5f24f))) ^ 0x3ad8025f
		lcg := NewLegacyLCG(wantSeed)
		want := lcg.NextIntN(10) == 0
		if got := off.IsSlimeChunk(cx, cz); got != want {
			t.Fatalf("vanilla IsSlimeChunk(%d,%d) = %v, want %v", cx, cz, got, want)
		}
	}
}

// TestLegacyLCGIsLikeTheOther compares the generator of the shield with the one that the land is made with.
func TestLegacyLCGIsLikeTheOther(t *testing.T) {
	for seed := int64(-500); seed < 500; seed++ {
		a, b := NewLegacyLCG(seed*982451653), random.NewLegacy(seed*982451653)
		for k := range int32(40) {
			if x, y := a.NextIntN(k+1), b.IntN(k+1); x != y {
				t.Fatalf("seed %d, number %d below %d: %d instead of %d", seed, k, k+1, x, y)
			}
		}
	}
}
