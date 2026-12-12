package example

type SimpleEmail struct {
	addres string
}

func NewSimpleEmail(addres string) *SimpleEmail {
	return &SimpleEmail{
		addres: addres,
	}
}

func (e *SimpleEmail) GetAddres() string {
	return e.addres
}
