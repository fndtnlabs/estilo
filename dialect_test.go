package estilo_test

import "github.com/fndtnlabs/estilo"

func dialects() map[string]func() *estilo.Dialect {
	return map[string]func() *estilo.Dialect{
		"css":      estilo.CSS,
		"scss":     estilo.SCSS,
		"tailwind": estilo.Tailwind,
		"zero": func() *estilo.Dialect {
			return &estilo.Dialect{}
		},
	}
}
