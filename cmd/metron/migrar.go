// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"metron.agnostica.dev/local"
)

// marca é como o produto aparece em toda tela, relatório e e-mail (decisão 40).
const marca = "metron.agnostica.dev"

// Até a 0.10.0, o produto usava um nome provisório.
const (
	nomeAntigo  = "gestaotokens"
	barraAntiga = "~/.gestaotokens/bin/gestaotokens linha"
)

// migrar leva a instalação de até a 0.10.0 para o nome atual, com o histórico e o extrato
// assinado intactos. O caminho antigo continua funcionando por um atalho: conversas abertas e
// automações que o usam não param.
func migrar() error {
	h, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	antiga, nova := filepath.Join(h, local.PastaAntiga), filepath.Join(h, local.PastaAtual)
	i, err := os.Lstat(antiga)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if i.IsDir() {
		if _, err := os.Lstat(nova); err == nil {
			return fmt.Errorf("existem duas pastas do programa, %s e %s; nada foi alterado. Guarde a que tem o seu histórico com o nome %s e rode de novo", antiga, nova, nova)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(antiga, nova); err != nil {
			return err
		}
		if err := atalho(antiga, nova); err != nil {
			return errors.Join(err, os.Rename(nova, antiga))
		}
		fmt.Printf("Histórico e extrato mantidos. A pasta agora é ~/%s.\n", local.PastaAtual)
	}
	// Daqui em diante, repetir é seguro: uma falha no meio se resolve rodando de novo.
	_ = claude("plugin", "uninstall", nomeAntigo+"@"+nomeAntigo)
	_ = claude("plugin", "marketplace", "remove", nomeAntigo)
	if err := os.RemoveAll(filepath.Join(nova, "plugin", nomeAntigo)); err != nil {
		return err
	}
	return trocarBarra(func(atual json.RawMessage) (json.RawMessage, error) {
		if comandoEm(atual) != barraAntiga {
			return atual, nil
		}
		return barraCom(atual, comandoDaBarra())
	})
}

func atalho(antiga, nova string) error {
	if runtime.GOOS == "windows" { // o nome provisório nunca foi distribuído para Windows
		return nil
	}
	return os.Symlink(filepath.Base(nova), antiga)
}

// programaAntigo deixa o nome provisório apontando para o programa instalado.
func programaAntigo(bin string) error {
	h, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if i, err := os.Lstat(filepath.Join(h, local.PastaAntiga)); err != nil || i.Mode()&os.ModeSymlink == 0 {
		return nil // nunca teve a versão antiga
	}
	velho := filepath.Join(filepath.Dir(bin), nomeAntigo)
	if err := os.Symlink(filepath.Base(bin), velho+".novo"); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return os.Rename(velho+".novo", velho)
}

func removerAtalho() error {
	h, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	a := filepath.Join(h, local.PastaAntiga)
	if i, err := os.Lstat(a); err != nil || i.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	return os.Remove(a)
}
