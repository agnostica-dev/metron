// SPDX-License-Identifier: FSL-1.1-ALv2

// Package extensoes lista os servidores MCP e os plugins que dão ferramentas e acesso aos
// agentes (decisão 43H). Lê só a configuração: nunca variáveis de ambiente, chaves ou argumentos,
// que podem conter senhas.
package extensoes

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Extensao é uma ferramenta ligada a um agente.
type Extensao struct {
	Nome       string `json:"nome"`
	Ferramenta string `json:"ferramenta"` // Claude Code ou Codex
	Tipo       string `json:"tipo"`       // mcp ou plugin
	Escopo     string `json:"escopo"`     // usuário, projeto ou local
	Origem     string `json:"origem"`     // pacote, programa ou endereço do servidor; nunca argumentos
	Projeto    string `json:"projeto,omitempty"`
}

type servidor struct {
	Type    string   `json:"type" toml:"type"`
	Command string   `json:"command" toml:"command"`
	Args    []string `json:"args" toml:"args"`
	URL     string   `json:"url" toml:"url"`
}

// lancadores rodam um pacote: a origem é o nome do pacote, não o lançador.
var lancadores = map[string]bool{"npx": true, "bunx": true, "uvx": true, "pipx": true, "pnpx": true, "dlx": true, "uv": true, "docker": true, "podman": true, "node": true, "python": true, "python3": true, "deno": true}

func origem(s servidor) string {
	if s.URL != "" {
		if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
			return u.Host
		}
		return "endereço inválido"
	}
	cmd := strings.TrimSuffix(filepath.Base(strings.ReplaceAll(s.Command, `\`, "/")), ".exe")
	if !lancadores[cmd] {
		return cmd
	}
	pular := map[string]bool{"run": true, "x": true, "exec": true, "dlx": true, "tool": true, "-y": true, "--yes": true, "-i": true, "--rm": true}
	for _, a := range s.Args {
		if pular[a] || strings.HasPrefix(a, "-") || strings.Contains(a, "=") {
			continue
		}
		if cmd == "node" || strings.HasPrefix(cmd, "python") || cmd == "deno" { // script local: só o nome do arquivo
			return cmd + " " + filepath.Base(a)
		}
		return a
	}
	return cmd
}

func lerJSON(caminho string, v any) error {
	b, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func mcps(ferramenta, escopo, projeto string, m map[string]servidor) (es []Extensao) {
	for n, s := range m {
		es = append(es, Extensao{Nome: n, Ferramenta: ferramenta, Tipo: "mcp", Escopo: escopo, Origem: origem(s), Projeto: projeto})
	}
	return es
}

func plugins(escopo, projeto string, m map[string]any) (es []Extensao) {
	for n, v := range m {
		if b, ok := v.(bool); ok && !b {
			continue
		}
		nome, loja, _ := strings.Cut(n, "@")
		es = append(es, Extensao{Nome: nome, Ferramenta: "Claude Code", Tipo: "plugin", Escopo: escopo, Origem: loja, Projeto: projeto})
	}
	return es
}

// DoProjeto lê só o que está no repositório: é o que a integração contínua confere.
func DoProjeto(raiz string) (es []Extensao, err error) {
	var mcp struct {
		Servidores map[string]servidor `json:"mcpServers"`
	}
	var cfg struct {
		Modelo  string         `json:"model"`
		Plugins map[string]any `json:"enabledPlugins"`
	}
	var cx struct {
		Servidores map[string]servidor `toml:"mcp_servers"`
	}
	err = errors.Join(lerJSON(filepath.Join(raiz, ".mcp.json"), &mcp), lerJSON(filepath.Join(raiz, ".claude", "settings.json"), &cfg))
	if b, e := os.ReadFile(filepath.Join(raiz, ".codex", "config.toml")); e == nil {
		_, e = toml.Decode(string(b), &cx)
		err = errors.Join(err, e)
	}
	es = append(append(append(es, mcps("Claude Code", "projeto", "", mcp.Servidores)...), plugins("projeto", "", cfg.Plugins)...), mcps("Codex", "projeto", "", cx.Servidores)...)
	ordenar(es)
	return es, err
}

// DaMaquina lê a configuração do usuário e a de cada projeto conhecido pelo Claude Code.
func DaMaquina(casa string) (es []Extensao, err error) {
	var cj struct {
		Servidores map[string]servidor `json:"mcpServers"`
		Projetos   map[string]struct {
			Servidores map[string]servidor `json:"mcpServers"`
		} `json:"projects"`
	}
	var cfg struct {
		Plugins map[string]any `json:"enabledPlugins"`
	}
	var cx struct {
		Servidores map[string]servidor `toml:"mcp_servers"`
	}
	err = errors.Join(lerJSON(filepath.Join(casa, ".claude.json"), &cj), lerJSON(filepath.Join(casa, ".claude", "settings.json"), &cfg))
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(casa, ".codex")
	}
	if b, e := os.ReadFile(filepath.Join(codex, "config.toml")); e == nil {
		_, e = toml.Decode(string(b), &cx)
		err = errors.Join(err, e)
	} else if !errors.Is(e, fs.ErrNotExist) {
		err = errors.Join(err, e)
	}
	es = append(append(append(es, mcps("Claude Code", "usuário", "", cj.Servidores)...), plugins("usuário", "", cfg.Plugins)...), mcps("Codex", "usuário", "", cx.Servidores)...)
	for p, x := range cj.Projetos {
		es = append(es, mcps("Claude Code", "local", p, x.Servidores)...)
		if _, e := os.Stat(p); e == nil {
			doP, e := DoProjeto(p)
			for i := range doP {
				doP[i].Projeto = p
			}
			es, err = append(es, doP...), errors.Join(err, e)
		}
	}
	ordenar(es)
	return es, err
}

func ordenar(es []Extensao) {
	sort.Slice(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Projeto != b.Projeto {
			return a.Projeto < b.Projeto
		}
		if a.Ferramenta != b.Ferramenta {
			return a.Ferramenta < b.Ferramenta
		}
		return a.Nome < b.Nome
	})
}
