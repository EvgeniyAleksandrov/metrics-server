package main

import (
	"fmt"

	"github.com/EvgeniyAleksandrov/metrics-server/example"
)

func main() {
	rUser := example.NewReseted(
		"John",
		uint64(24),
		[]string{"employer", "administrator", "db_user"},
		example.NewSimpleEmail("fffff@email.ru"),
	)

	fmt.Println(rUser)

	rUser.Reset()

	fmt.Println(rUser)
}
