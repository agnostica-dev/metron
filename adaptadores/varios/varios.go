// SPDX-License-Identifier: FSL-1.1-ALv2

// Package varios junta os logs de todos os agentes encontrados na máquina.
package varios

import (
	"errors"
	"strings"

	"metron.agnostica.dev/nucleo"
)

// Adaptador encaminha cada log ao adaptador do agente que o gravou.
type Adaptador struct {
	todos  []nucleo.Adaptador
	usados []string
}

// Novo recebe um adaptador por agente.
func Novo(as ...nucleo.Adaptador) *Adaptador { return &Adaptador{todos: as} }

// Nome lista só os agentes com algum log.
func (v *Adaptador) Nome() string { return strings.Join(v.usados, " e ") }

// Fontes reúne os logs. O problema de um agente não impede a medição dos outros.
func (v *Adaptador) Fontes() (todas []nucleo.Fonte, err error) {
	v.usados = nil
	for _, a := range v.todos {
		fs, e := a.Fontes()
		err = errors.Join(err, e)
		for i := range fs {
			fs[i].Agente = a.Nome()
		}
		if len(fs) > 0 {
			v.usados = append(v.usados, a.Nome())
		}
		todas = append(todas, fs...)
	}
	return todas, err
}

// Ler usa o adaptador do agente da fonte.
func (v *Adaptador) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	for _, a := range v.todos {
		if a.Nome() == f.Agente {
			return a.Ler(f)
		}
	}
	return nil, errors.New("agente desconhecido: " + f.Agente)
}
