package audit

// Event фиксирует время обновления в Unix-секундах, имена метрик и IP-адрес клиента.
type Event struct {
	TS        int64    `json:"ts"`
	Metrics   []string `json:"metrics"`
	IPAddress string   `json:"ip_address"`
}
