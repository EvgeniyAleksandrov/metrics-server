// Package pool предоставляет типобезопасный пул объектов со сбросом состояния.
package pool

import (
	"reflect"
	"sync"
)

// Pool повторно использует объекты типа T.
// Пул необходимо создавать через New и не копировать после первого использования.
type Pool[T interface{ Reset() }] struct {
	pool sync.Pool
}

// New создаёт пул, который использует factory при отсутствии сохранённых объектов.
func New[T interface{ Reset() }](factory func() T) *Pool[T] {
	return &Pool[T]{
		pool: sync.Pool{
			New: func() any {
				return factory()
			},
		},
	}
}

// Get возвращает сохранённый объект или создаёт новый через фабрику.
func (p *Pool[T]) Get() T {
	return p.pool.Get().(T)
}

// Put сбрасывает состояние объекта и возвращает его в пул.
// Nil-указатели игнорируются.
func (p *Pool[T]) Put(value T) {
	reflected := reflect.ValueOf(value)
	if reflected.Kind() == reflect.Pointer && reflected.IsNil() {
		return
	}

	value.Reset()
	p.pool.Put(value)
}
