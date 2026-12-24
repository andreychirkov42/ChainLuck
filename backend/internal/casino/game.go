package casino

const (
	CoinFlip uint8 = iota
	Roulette
	Dice
)

const (
	Heads uint8 = iota
	Tails
	Red
	Black
	Zero
	UnderSeven
	OverSeven
	ExactSeven
)

func ValidGameChoice(game, choice uint8) bool {
	switch game {
	case CoinFlip:
		return choice == Heads || choice == Tails
	case Roulette:
		return choice >= Red && choice <= Zero
	case Dice:
		return choice >= UnderSeven && choice <= ExactSeven
	default:
		return false
	}
}
