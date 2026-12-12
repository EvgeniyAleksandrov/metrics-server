//go:generate go run github.com/EvgeniyAleksandrov/metrics-server/cmd/reset
package example

import "fmt"

type Email interface {
	GetAddres() string
}

// generate:reset
type Reseted struct {
	name  string
	age   uint64
	roles []string
	email Email
}

func NewReseted(name string, age uint64, roles []string, email Email) *Reseted {
	return &Reseted{
		name:  name,
		age:   age,
		roles: roles,
		email: email,
	}
}

func (r *Reseted) String() string {
	em := r.email
	if em == nil {
		em = NewSimpleEmail("NotInitalized")
	}

	return fmt.Sprintf(
		"User(name:%s, age:%d, roles:%v, email:%v)",
		r.name,
		r.age,
		r.roles,
		em,
	)
}
