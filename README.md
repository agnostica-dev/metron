# metron.agnostica.dev

**Open AI-usage governance for teams.** Measure, reduce and prove how your team uses AI coding agents, without reading a single conversation.

- **Measure:** reads the logs that Claude Code and Codex already write, and splits cost by day, model and cause of waste. Every number is labelled measured, estimated or simulated.
- **Reduce:** warns when continuing a long conversation costs more than summarizing and starting over. The decision stays with the person, and nothing is cut automatically.
- **Govern:** a `metron.toml` policy file in the repository lists allowed models, the data sensitivity level and approved MCP servers. It is enforced in Claude Code and checked in CI with `metron verificar`.
- **Prove:** every figure goes into a hash-chained, Ed25519-signed ledger, with optional daily timestamps on the Bitcoin blockchain through OpenTimestamps. An independent verifier in plain Python is included.
- **Integrate:** exports `gen_ai.client.token.usage` and cost through OpenTelemetry (OTLP/HTTP).

Privacy by design: no proxy, no credentials, no conversation content. Only totals ever leave the machine, and only if the person opts in.

The interface and docs are in Portuguese (Brazil). English is coming.

- Usage: [LEIA-ME.md](LEIA-ME.md)
- Ledger format: [docs/formato-extrato.md](docs/formato-extrato.md)
- Open price table: [docs/precos.md](docs/precos.md)
- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md). Security: [SECURITY.md](SECURITY.md)

Licensed under the Functional Source License, FSL-1.1-ALv2: you may use, read, modify and audit the code for any purpose except offering a competing product or service. Each release becomes Apache 2.0 two years after it is published. The team dashboard and the hosted service are a separate product.
