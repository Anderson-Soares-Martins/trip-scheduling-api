# API de escala de viagens

Serviço em Go e PostgreSQL que recebe viagens do sistema legado, aloca motorista e veículo, gera a escala do dia e exporta um arquivo de largura fixa.

## Como subir

```bash
docker compose up --build
```

A API escuta em `http://localhost:8080` e o banco só fica acessível pela rede interna do compose. Para zerar o banco: `docker compose down -v`.

| Variável | Padrão | Uso |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://escala:escala@db:5432/escala?sslmode=disable` | Conexão com o banco |
| `HTTP_ADDR` | `:8080` | Endereço do servidor |
| `MIN_REST` | `8h` | Descanso mínimo do motorista, no formato de `time.ParseDuration`; zero é aceito, negativo não |

```bash
curl -i http://localhost:8080/healthz
```

## Como testar

```bash
make test       # tudo, inclusive integração com Postgres via testcontainers (precisa de Docker)
make test-unit  # só os testes sem banco (go test -short), sem Docker
make lint       # go vet e gofmt -l
```

## Decisões

| ID | Decisão | Alternativa considerada |
| --- | --- | --- |
| D23 | `GET /healthz` responde 503 `database_unavailable` quando o ping no banco falha, com timeout de 2s. | 500, que sinaliza erro do serviço e não indisponibilidade de dependência. |
