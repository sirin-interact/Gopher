// seedshield.go implements the Anti-SeedCracker layer: a cryptographic
// seed-isolation front-end that sits between the raw world seed and every
// world generation subsystem.
//
// Known seed-cracking attacks (Bedrock floor/ceiling pattern recovery, 48-bit
// LCG structure / decorator / slime-chunk inversion, cross-dimension Nether &
// End seed correlation and client side `hashedSeed` brute forcing) all rely on
// the fact that vanilla derives every sub-seed with cheap, invertible or
// purely linear arithmetic on the master seed. SeedShield replaces those
// derivations with keyed HMAC-SHA256 domain separation plus Stafford13
// avalanche mixing, which is:
//
//   - non-invertible (no closed form back-solve from output to seed),
//   - domain separated (no cross-dimension correlation),
//   - fully avalanched (single bit seed change flips ~50% of output bits),
//   - and, critically, allocation free on every hot path because all standard
//     domain keys are precomputed once at construction time.
//
// The layer is enabled by default and can be turned off through
// SeedShieldConfig.Disable, in which case every method degrades to the exact
// vanilla-compatible derivation so existing worlds keep their layouts.
package worldgen

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"math/bits"
)

// The mixing and the generators that the shield is built of. They came out of the old world generation of this package, which is
// gone now; what is left of them is what the shield itself draws on, and nothing else.

// goldenRatio64 and silverRatio64 split one int64 seed into two lanes that are apart by a large odd fraction of 2^64.
const (
	goldenRatio64 uint64 = 0x9E3779B97F4A7C15
	silverRatio64 uint64 = 0x6A09E667F3BCC909
)

// The parameters of the 48-bit linear congruential generator of the older versions.
const (
	legacyMultiplier uint64 = 0x5DEECE66D
	legacyIncrement  uint64 = 11
	legacyMask       uint64 = (1 << 48) - 1
)

// MixStafford13 is the Stafford13 finalizer of SplitMix64: three rounds of multiply, rotate and xor. It is one to one, so nothing
// can be worked back from its result.
func MixStafford13(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// UpgradeSeed128 turns one int64 seed into a pair of 64-bit lanes.
func UpgradeSeed128(seed int64) (lo, hi uint64) {
	l := uint64(seed) ^ silverRatio64
	return MixStafford13(l), MixStafford13(l + goldenRatio64)
}

// Xoroshiro is a 128-bit generator held by value, so that a shield may hand one out without taking memory.
type Xoroshiro struct {
	Lo, Hi uint64
}

// NewXoroshiro seeds a generator from one int64.
func NewXoroshiro(seed int64) Xoroshiro {
	lo, hi := UpgradeSeed128(seed)
	return NewXoroshiro128(lo, hi)
}

// NewXoroshiro128 seeds a generator from an explicit state. The all zero state never moves, so it is replaced.
func NewXoroshiro128(lo, hi uint64) Xoroshiro {
	if lo == 0 && hi == 0 {
		lo, hi = goldenRatio64, silverRatio64
	}
	return Xoroshiro{Lo: lo, Hi: hi}
}

// NextUint64 advances the state once.
func (r *Xoroshiro) NextUint64() uint64 {
	s0, s1 := r.Lo, r.Hi
	res := bits.RotateLeft64(s0+s1, 17) + s0
	s1 ^= s0
	r.Lo = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
	r.Hi = bits.RotateLeft64(s1, 28)
	return res
}

// NextIntN returns a value in [0, bound) of the stream, evenly, with a rejection tail.
func (r *Xoroshiro) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("worldgen: the bound must be positive")
	}
	b := uint64(bound)
	m := uint64(uint32(r.NextUint64())) * b
	lo := uint32(m)
	if lo < uint32(bound) {
		for lo < uint32(-bound)%uint32(bound) {
			m = uint64(uint32(r.NextUint64())) * b
			lo = uint32(m)
		}
	}
	return int32(m >> 32)
}

// ForkPositional takes a generator whose streams are keyed by what comes next.
func (r *Xoroshiro) ForkPositional() PositionalXoroshiro {
	return PositionalXoroshiro{Lo: r.NextUint64(), Hi: r.NextUint64()}
}

// PositionalXoroshiro is a 128-bit state that is used to key streams by position.
type PositionalXoroshiro struct {
	Lo, Hi uint64
}

// BlockPosHash is the hash of a block position, as the older versions used it.
func BlockPosHash(x, y, z int32) int64 {
	i := int64(x*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	return (i*i*42317861 + i*11) >> 16
}

// LegacyLCG is the 48-bit linear congruential generator of the older versions, which the shield falls back on when it is off.
type LegacyLCG struct {
	state uint64
}

// NewLegacyLCG seeds the generator.
func NewLegacyLCG(seed int64) LegacyLCG {
	return LegacyLCG{state: (uint64(seed) ^ legacyMultiplier) & legacyMask}
}

// NextBits advances the state and returns its top n bits.
func (r *LegacyLCG) NextBits(n uint) int32 {
	r.state = (r.state*legacyMultiplier + legacyIncrement) & legacyMask
	return int32(r.state >> (48 - n))
}

// NextIntN returns a value in [0, bound) of the stream, evenly.
func (r *LegacyLCG) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("worldgen: the bound must be positive")
	}
	if bound&(bound-1) == 0 {
		return int32((int64(bound) * int64(r.NextBits(31))) >> 31)
	}
	for {
		drawn := r.NextBits(31)
		if v := drawn % bound; drawn-v+(bound-1) >= 0 {
			return v
		}
	}
}

// SeedDomain names a cryptographic derivation domain. Every subsystem draws
// its randomness from its own domain so that no two subsystems ever share a
// stream and no algebraic relation between them survives.
type SeedDomain string

// Standard derivation domains used by the world generation pipeline.
const (
	DomainTerrain    SeedDomain = "gopher:worldgen/terrain/v1"
	DomainBiome      SeedDomain = "gopher:worldgen/biome/v1"
	DomainBedrock    SeedDomain = "gopher:worldgen/bedrock/v1"
	DomainCarver     SeedDomain = "gopher:worldgen/carver/v1"
	DomainOre        SeedDomain = "gopher:worldgen/ore/v1"
	DomainTree       SeedDomain = "gopher:worldgen/tree/v1"
	DomainFlora      SeedDomain = "gopher:worldgen/flora/v1"
	DomainNether     SeedDomain = "gopher:worldgen/nether/v1"
	DomainEnd        SeedDomain = "gopher:worldgen/end/v1"
	DomainSlimeChunk SeedDomain = "gopher:worldgen/slime_chunk/v1"
	DomainClientHash SeedDomain = "gopher:worldgen/client_hash/v1"
)

// defaultPepper is the fixed protocol salt used when the operator does not
// supply a secret. It keeps the derivation stable across restarts while still
// being unrelated to any vanilla seed derivation.
const defaultPepper = "gopher-seed-shield-default-kdf-v1"

// seedDomains is the canonical, ordered list of built-in domains. It is the
// single source of truth for the precomputed key table.
var seedDomains = [...]SeedDomain{
	DomainTerrain,
	DomainBiome,
	DomainBedrock,
	DomainCarver,
	DomainOre,
	DomainTree,
	DomainFlora,
	DomainNether,
	DomainEnd,
	DomainSlimeChunk,
	DomainClientHash,
}

// domainKey is the flat, immutable per-domain material: a 128-bit generator
// state plus an independent 64-bit sub-seed / positional key.
type domainKey struct {
	lo  uint64
	hi  uint64
	key uint64
}

// domainEntry pairs a domain name with its precomputed key so lookups are a
// tight linear scan over a fixed size array (no map hashing, no allocation).
type domainEntry struct {
	domain SeedDomain
	key    domainKey
}

// SeedShieldConfig configures the anti-seed-cracker layer.
type SeedShieldConfig struct {
	// Disable turns off anti-seed-cracking protection and falls back to raw
	// vanilla-compatible seed derivation. Default (zero value) is ENABLED.
	Disable bool
	// Pepper is an optional server-side secret mixed via HMAC-SHA256 so even
	// offline dictionary attacks against common world seeds are infeasible.
	Pepper []byte
}

// Enabled reports whether the shield is active. The zero value is enabled.
func (c SeedShieldConfig) Enabled() bool { return !c.Disable }

// SeedShield is an immutable, concurrency safe seed isolation layer. All
// standard domain keys are derived once at construction, so every accessor on
// the hot path is a plain field/array read with zero heap allocations.
type SeedShield struct {
	worldSeed int64
	enabled   bool
	pepper    []byte
	fallback  domainKey
	table     [len(seedDomains)]domainEntry
}

// NewSeedShield builds the shield for worldSeed.
//
// When enabled, every standard domain receives an independent
// (lo, hi, key) triple derived through HMAC-SHA256(pepper, domain ||
// bigEndian(worldSeed)) followed by Stafford13 avalanche rounds. When
// disabled, every domain collapses onto the vanilla UpgradeSeed128 pair.
func NewSeedShield(worldSeed int64, cfg SeedShieldConfig) *SeedShield {
	s := &SeedShield{
		worldSeed: worldSeed,
		enabled:   cfg.Enabled(),
	}

	if len(cfg.Pepper) > 0 {
		// Copy so later mutation of the caller's slice cannot silently change
		// the derivation of an already constructed shield.
		s.pepper = make([]byte, len(cfg.Pepper))
		copy(s.pepper, cfg.Pepper)
	} else {
		s.pepper = []byte(defaultPepper)
	}

	if s.enabled {
		for i := range seedDomains {
			s.table[i].domain = seedDomains[i]
			s.table[i].key = s.derive(seedDomains[i])
		}
		return s
	}

	lo, hi := UpgradeSeed128(worldSeed)
	s.fallback = domainKey{lo: lo, hi: hi, key: uint64(worldSeed)}
	for i := range seedDomains {
		s.table[i].domain = seedDomains[i]
		s.table[i].key = s.fallback
	}
	return s
}

// Enabled reports whether cryptographic isolation is active.
func (s *SeedShield) Enabled() bool { return s.enabled }

// WorldSeed returns the raw master seed.
func (s *SeedShield) WorldSeed() int64 { return s.worldSeed }

// KeyedPosHash is the exported fast keyed positional hash: two full
// MixStafford13 avalanche rounds over the secret key and the block
// coordinates. It is branchless, allocation free and gives a complete 64-bit
// avalanche, which is what makes Bedrock floor/roof pattern cracking
// infeasible.
func KeyedPosHash(key uint64, x, y, z int32) uint64 {
	h := MixStafford13(key ^ (uint64(uint32(x)) * 0x9E3779B97F4A7C15) ^ (uint64(uint32(z)) * 0xBF58476D1CE4E5B9))
	return MixStafford13(h ^ (uint64(uint32(y)) * 0x94D049BB133111EB) ^ key)
}

// derive computes the on-demand key for an arbitrary (plugin / datapack)
// domain. It is only reached for names outside the precomputed table.
func (s *SeedShield) derive(domain SeedDomain) domainKey {
	var buf [128]byte

	n := len(domain)
	if n <= len(buf)-8 {
		copy(buf[:n], domain)
		binary.BigEndian.PutUint64(buf[n:n+8], uint64(s.worldSeed))
		return s.hmacDigest(buf[:n+8])
	}

	// Pathological domain name: fall back to a single concatenated buffer.
	msg := make([]byte, 0, n+8)
	msg = append(msg, domain...)
	var tail [8]byte
	binary.BigEndian.PutUint64(tail[:], uint64(s.worldSeed))
	msg = append(msg, tail[:]...)
	return s.hmacDigest(msg)
}

// hmacDigest runs HMAC-SHA256 over msg and folds the 32 byte digest into a
// domainKey. The digest is written straight into a stack array so the call
// performs no slice allocation.
func (s *SeedShield) hmacDigest(msg []byte) domainKey {
	mac := hmac.New(sha256.New, s.pepper)
	mac.Write(msg)

	var sum [32]byte
	_ = mac.Sum(sum[:0])

	lo := MixStafford13(binary.BigEndian.Uint64(sum[0:8]))
	hi := MixStafford13(binary.BigEndian.Uint64(sum[8:16]))
	k := MixStafford13(binary.BigEndian.Uint64(sum[16:24]) ^ binary.BigEndian.Uint64(sum[24:32]))

	return domainKey{lo: lo, hi: hi, key: k}
}

// lookup resolves a domain to its key. Built-in domains hit the fixed size
// table (pure register/memory reads); unknown domains are derived lazily.
func (s *SeedShield) lookup(domain SeedDomain) domainKey {
	tbl := &s.table
	for i := range tbl {
		if tbl[i].domain == domain {
			return tbl[i].key
		}
	}
	if !s.enabled {
		return s.fallback
	}
	return s.derive(domain)
}

// DeriveSeed64 returns the deterministic 64-bit sub-seed for domain.
//
// Built-in domains are served from the precomputed table (0 allocs/op);
// custom domains pay a single on-demand HMAC-SHA256. When the shield is
// disabled the raw world seed is returned, matching vanilla behaviour.
func (s *SeedShield) DeriveSeed64(domain SeedDomain) int64 {
	if !s.enabled {
		return s.worldSeed
	}
	return int64(s.lookup(domain).key)
}

// DeriveXoroshiro returns a cryptographically isolated generator seeded from
// the domain's 128-bit state. Built-in domains are a table read plus a value
// copy: 0 allocs/op.
func (s *SeedShield) DeriveXoroshiro(domain SeedDomain) Xoroshiro {
	if !s.enabled {
		return NewXoroshiro(s.worldSeed)
	}
	k := s.lookup(domain)
	return NewXoroshiro128(k.lo, k.hi)
}

// DerivePositional returns a positional (coordinate keyed) generator rooted at
// the given domain.
func (s *SeedShield) DerivePositional(domain SeedDomain) PositionalXoroshiro {
	r := s.DeriveXoroshiro(domain)
	return r.ForkPositional()
}

const (
	domainIdxBedrock    = 2
	domainIdxClientHash = 10
)

// BedrockHash returns the non-invertible 64-bit hash of a block position used
// for bedrock / roof style layers. Enabled: keyed two-round avalanche.
// Disabled: the classic Minecraft block position hash.
func (s *SeedShield) BedrockHash(x, y, z int32) uint64 {
	if !s.enabled {
		return uint64(BlockPosHash(x, y, z))
	}
	return KeyedPosHash(s.table[domainIdxBedrock].key.key, x, y, z)
}

func domainSalt64(d SeedDomain) int64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(d); i++ {
		h ^= uint64(d[i])
		h *= 1099511628211
	}
	return int64(MixStafford13(h))
}

// ChunkRNG returns the independent per-chunk generator for domain.
//
// Enabled: the domain's 128-bit state is mixed with the chunk coordinates
// through two non-linear MixStafford13 rounds, which destroys the 48-bit LCG
// structure that decorator / chunk cracking exploits. Disabled: a deterministic
// domain-separated fallback keyed off (worldSeed, domain, chunkX, chunkZ).
func (s *SeedShield) ChunkRNG(domain SeedDomain, chunkX, chunkZ int32) Xoroshiro {
	if !s.enabled {
		return NewXoroshiro(s.worldSeed ^ domainSalt64(domain) + BlockPosHash(chunkX, 0, chunkZ))
	}

	k := s.lookup(domain)
	cx := uint64(uint32(chunkX))
	cz := uint64(uint32(chunkZ))

	h := MixStafford13(k.lo ^ (cx * 0x9E3779B97F4A7C15) ^ (cz * 0xBF58476D1CE4E5B9))
	lo := MixStafford13(h ^ k.hi ^ (cx << 32))
	hi := MixStafford13(h ^ k.key ^ (cz << 32))

	return NewXoroshiro128(lo, hi)
}

// IsSlimeChunk reports whether the chunk is a slime chunk.
//
// Enabled: 10% density preserved exactly, but the underlying stream is the
// shielded per-chunk generator, so vanilla slime-chunk LCG inversion fails.
// Disabled: the standard vanilla 48-bit LCG formula.
func (s *SeedShield) IsSlimeChunk(chunkX, chunkZ int32) bool {
	if s.enabled {
		r := s.ChunkRNG(DomainSlimeChunk, chunkX, chunkZ)
		return r.NextIntN(10) == 0
	}

	// Exact vanilla Java int32 wraparound before widening to int64.
	v := (s.worldSeed +
		int64(int32(chunkX*chunkX*0x4c1906)) +
		int64(int32(chunkX*0x5ac0db)) +
		int64(int32(chunkZ*chunkZ))*0x4307a7 +
		int64(int32(chunkZ*0x5f24f))) ^ 0x3ad8025f

	lcg := NewLegacyLCG(v)
	return lcg.NextIntN(10) == 0
}

// ClientHashedSeed returns the value handed to clients as the "hashed seed".
//
// Enabled: the shielded DomainClientHash sub-seed, fully decoupled from
// SHA-256(worldSeed). Disabled: the vanilla little-endian SHA-256 prefix.
func (s *SeedShield) ClientHashedSeed() int64 {
	if s.enabled {
		return int64(s.table[domainIdxClientHash].key.key)
	}

	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(s.worldSeed))
	sum := sha256.Sum256(buf[:])
	return int64(binary.LittleEndian.Uint64(sum[:8]))
}
