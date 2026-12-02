package params

// Update содержит параметры обновления метрики: Value задаёт новое значение gauge, а Delta — приращение counter.
type Update struct {
	ID    string   `json:"id"`
	MType string   `json:"type"`
	Value *float64 `json:"value,omitempty"`
	Delta *int64   `json:"delta,omitempty"`
}
