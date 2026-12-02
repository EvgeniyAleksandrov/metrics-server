package metric

type Value interface {
	Type() ValueType
}

// Metric связывает имя метрики с её типизированным значением.
type Metric struct {
	name  Name
	value Value
}

// NewMetric создаёт метрику с указанными именем и значением.
func NewMetric(name Name, value Value) *Metric {
	return &Metric{
		name:  name,
		value: value,
	}
}

// Name возвращает имя метрики.
func (m *Metric) Name() Name {
	return m.name
}

// Value возвращает типизированное значение метрики как any.
func (m *Metric) Value() any {
	return m.value
}

// Type возвращает тип значения метрики.
func (m *Metric) Type() ValueType {
	return m.value.Type()
}
