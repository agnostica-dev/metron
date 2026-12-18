// SPDX-License-Identifier: FSL-1.1-ALv2

package local

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"time"

	"metron.agnostica.dev/nucleo"
)

// ConfigLimites é a escolha do usuário para o aviso de limite (decisão 31A). Vem desligado.
type ConfigLimites struct {
	Ligado bool    `json:"ligado"`
	Pct    float64 `json:"aviso_pct"`
	// Barra é a barra de status que a pessoa já usava, para continuar mostrando e devolver.
	Barra json.RawMessage `json:"barra_anterior,omitempty"`
}

func (p *Pasta) LerLimites() (c ConfigLimites, err error) {
	b, err := os.ReadFile(p.arq("limites.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	return c, err
}

func (p *Pasta) SalvarLimites(c ConfigLimites) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return p.trocar("limites.json", b)
}

// trocar grava o arquivo inteiro de uma vez.
func (p *Pasta) trocar(nome string, b []byte) error {
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	return Trocar(p.arq(nome), b, 0o600)
}

// Trocar grava ao lado e renomeia: quem lê nunca vê o arquivo pela metade.
func Trocar(arq string, b []byte, modo fs.FileMode) error {
	novo := arq + ".gt-novo"
	f, err := os.OpenFile(novo, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, modo)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(novo, arq)
	}
	if err != nil {
		os.Remove(novo)
	}
	return err
}

const maxLeituras = 1 << 20

// GuardarLeitura acrescenta uma leitura. Passando de 1 MB, ficam os últimos 8 dias.
func (p *Pasta) GuardarLeitura(a nucleo.Amostra) error {
	if x, err := os.Stat(p.arq("leituras.jsonl")); err == nil && x.Size() > maxLeituras {
		as, err := p.Leituras()
		if err != nil {
			return err
		}
		var b []byte
		for _, v := range as {
			if a.Quando.Sub(v.Quando) < 8*24*time.Hour {
				l, err := json.Marshal(v)
				if err != nil {
					return err
				}
				b = append(append(b, l...), '\n')
			}
		}
		if err := p.trocar("leituras.jsonl", b); err != nil {
			return err
		}
	}
	return p.acrescentar("leituras.jsonl", a)
}

// Leituras devolve o que a barra de status já registrou.
func (p *Pasta) Leituras() (as []nucleo.Amostra, err error) {
	f, err := os.Open(p.arq("leituras.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		var a nucleo.Amostra
		if json.Unmarshal(s.Bytes(), &a) == nil && a.Minutos > 0 {
			as = append(as, a)
		}
	}
	return as, s.Err()
}
