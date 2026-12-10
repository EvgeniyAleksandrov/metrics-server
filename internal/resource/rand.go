package resource

import (
	"math/rand/v2"
)

const RandomType Type = "random"

// Random хранит случайное значение, обновляемое в каждом цикле опроса.
type Random struct {
	randValue float64
}

func NewRandom() *Random {
	return &Random{
		randValue: rand.Float64(),
	}
}

func (r *Random) Get() any {
	return r.randValue
}

func (r *Random) Type() Type {
	return RandomType
}

// Update заменяет сохранённое значение новым случайным числом.
func (r *Random) Update() error {
	r.randValue = rand.Float64()
	return nil
}
