package audit

// Event фиксирует время обновления в Unix-секундах, имена метрик и IP-адрес клиента.
type Event struct {
	IPAddress string   `json:"ip_address"`
	Metrics   []string `json:"metrics"`
	TS        int64    `json:"ts"`
}
