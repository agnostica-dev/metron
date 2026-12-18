// SPDX-License-Identifier: FSL-1.1-ALv2

package extensoes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func w(t *testing.T, c, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(c), 0o755)
	if err := os.WriteFile(c, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOrigemNuncaMostraArgumentos(t *testing.T) {
	casos := map[string]servidor{
		"@modelcontextprotocol/server-postgres": {Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-postgres", "postgresql://u:SENHA@h/db"}},
		"mcp.exemplo.com":                       {Type: "http", URL: "https://token:SENHA@mcp.exemplo.com/sse?k=SENHA"},
		"ghcr.io/github/github-mcp-server":      {Command: "docker", Args: []string{"run", "-i", "--rm", "-e", "GITHUB_TOKEN=SENHA", "ghcr.io/github/github-mcp-server"}},
		"meu-servidor":                          {Command: `C:\ferramentas\meu-servidor.exe`, Args: []string{"--chave", "SENHA"}},
		"node index.js":                         {Command: "node", Args: []string{"/home/x/cliente-secreto/index.js"}},
		"mcp-server-git":                        {Command: "uvx", Args: []string{"mcp-server-git", "--repository", "/x"}},
	}
	for esperado, s := range casos {
		if o := origem(s); o != esperado || strings.Contains(o, "SENHA") {
			t.Errorf("%+v: %q", s, o)
		}
	}
}

func TestDaMaquina(t *testing.T) {
	casa := t.TempDir()
	repo := filepath.Join(casa, "repo")
	w(t, filepath.Join(casa, ".claude.json"), `{"mcpServers":{"busca":{"command":"npx","args":["-y","pacote-busca"]}},
	 "projects":{"`+repo+`":{"mcpServers":{"banco":{"command":"uvx","args":["mcp-banco"]}}},"/sumiu":{}}}`)
	w(t, filepath.Join(casa, ".claude", "settings.json"), `{"enabledPlugins":{"metron@metron":true,"velho@loja":false}}`)
	w(t, filepath.Join(casa, ".codex", "config.toml"), "model = \"gpt-5\"\n[mcp_servers.docs]\nurl = \"https://docs.exemplo.com/mcp\"\n")
	w(t, filepath.Join(repo, ".mcp.json"), `{"mcpServers":{"github":{"type":"http","url":"https://api.githubcopilot.com/mcp/"}}}`)
	t.Setenv("CODEX_HOME", "")
	es, err := DaMaquina(casa)
	if err != nil {
		t.Fatal(err)
	}
	var vistos []string
	for _, e := range es {
		vistos = append(vistos, e.Escopo+":"+e.Nome+":"+e.Origem)
	}
	got := strings.Join(vistos, " ")
	for _, q := range []string{"usuário:busca:pacote-busca", "usuário:metron:metron", "usuário:docs:docs.exemplo.com", "local:banco:mcp-banco", "projeto:github:api.githubcopilot.com"} {
		if !strings.Contains(got, q) {
			t.Errorf("faltou %s em %s", q, got)
		}
	}
	if strings.Contains(got, "velho") {
		t.Error("plugin desligado listado")
	}
	if _, err := DaMaquina(t.TempDir()); err != nil {
		t.Fatal("sem configuração não é erro:", err)
	}
	w(t, filepath.Join(casa, ".claude.json"), "{quebrado")
	if _, err := DaMaquina(casa); err == nil {
		t.Fatal("arquivo quebrado precisa aparecer")
	}
}
