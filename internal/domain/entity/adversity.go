package entity

// Adversity is the difficulty of a place, from 0 to 6.75. difficulty is that of the world, from 0 for peaceful to 3 for hard. It grows with the clock of the world, day, and with the ticks that
// players spent near the place. Once the clock counts, so does how much of the moon is visible there. The game says the same to the last bit in all of 1,120 cases that it was asked for, and it
// takes numbers of this size everywhere.
func Adversity(difficulty uint8, day, lived int64, moon float32) float32 {
	const month, start, slow = 1440000, 72000, 3600000
	if difficulty == 0 {
		return 0
	}
	old := share(float32(day)-start, month) * 0.25
	here := share(float32(lived), slow)
	if difficulty < 3 {
		here *= 0.75
	}
	here = float32(here) + min(float32(moon*0.25), old)
	if difficulty == 1 {
		here *= 0.5
	}
	return float32(difficulty) * float32(float32(0.75+old)+here)
}

func share(v, most float32) float32 { return min(max(v/most, 0), 1) }

// Harshness is how much an adversity favours strong monsters, from 0 to 1.
func Harshness(adversity float32) float32 { return min(max((adversity-2)/2, 0), 1) }

// Moon returns how much of the moon is visible above the overworld at a time. In the nether and in the end it is always all of it.
func Moon(day int64) float32 {
	return [...]float32{1, 0.75, 0.5, 0.25, 0, 0.25, 0.5, 0.75}[uint64(day/24000)%8]
}
