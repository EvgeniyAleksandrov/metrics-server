package resource

const PullCounterType Type = "pollCount-counter"

// PollCounter подсчитывает циклы опроса с последнего чтения.
type PollCounter struct {
	pollCount int64
}

func NewPollCounter() *PollCounter {
	return &PollCounter{}
}

func (c *PollCounter) Type() Type {
	return PullCounterType
}

// Get возвращает накопленное число опросов и сбрасывает счётчик в ноль.
func (c *PollCounter) Get() any {
	value := c.pollCount
	c.pollCount = 0

	return value
}

func (c *PollCounter) Update() error {
	c.pollCount++
	return nil
}
