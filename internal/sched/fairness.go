package sched

import "math/big"

// Jain gives Jain's index (sum x)^2 / (n * sum x^2). It is 1 when all loads
// are equal, and 1 for an empty or all-zero list.
func Jain(loads []*big.Rat) float64 {
	sum, squares := new(big.Rat), new(big.Rat)
	for _, x := range loads {
		sum.Add(sum, x)
		squares.Add(squares, new(big.Rat).Mul(x, x))
	}
	if len(loads) == 0 || squares.Sign() == 0 {
		return 1.0
	}
	num := new(big.Rat).Mul(sum, sum)
	den := new(big.Rat).Mul(big.NewRat(int64(len(loads)), 1), squares)
	f, _ := new(big.Rat).Quo(num, den).Float64()
	return f
}

// Fairness is the fairness summary for a population.
type Fairness struct {
	Score    float64
	MinHours float64
	MaxHours float64
	ZeroIDs  []string // people in the population with no shift (FAIR001 in assign)
}

// Measure finds the fairness for the person IDs in population.
func Measure(people map[string]*Person, minutes map[string]int, population []string) Fairness {
	f := Fairness{ZeroIDs: []string{}}
	var loads []*big.Rat
	for i, id := range population {
		m := minutes[id]
		loads = append(loads, loadOf(m, people[id].MaxHours))
		h := float64(m) / 60
		if i == 0 || h < f.MinHours {
			f.MinHours = h
		}
		if i == 0 || h > f.MaxHours {
			f.MaxHours = h
		}
		if m == 0 {
			f.ZeroIDs = append(f.ZeroIDs, id)
		}
	}
	f.Score = Jain(loads)
	return f
}
