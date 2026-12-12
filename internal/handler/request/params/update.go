package params

// Update содержит параметры обновления метрики: Value задаёт новое значение gauge, а Delta — приращение counter.
type Update struct {
	Value *float64 `json:"value,omitempty"`
	Delta *int64   `json:"delta,omitempty"`
	ID    string   `json:"id"`
	MType string   `json:"type"`
}
