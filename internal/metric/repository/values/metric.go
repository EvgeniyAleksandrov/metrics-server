package values

// Gauge содержит новое абсолютное значение метрики для сохранения.
type Gauge struct {
	Name  string
	Value float64
}

// Counter содержит приращение, которое хранилище добавляет к текущему значению метрики.
type Counter struct {
	Name  string
	Delta int64
}
