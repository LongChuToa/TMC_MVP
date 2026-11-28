package factory

import "time"

type Factory struct {
	FactoryID string
	Code      string
	Name      string
	Timezone  string
	CreatedAt time.Time
}
