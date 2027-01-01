//go:build !race

package race

const Enabled = false

// Apart calls do for every number below n, one after the other.
func Apart(n, workers int, do func(worker, i int)) {
	for i := range n {
		do(i%workers, i)
	}
}
