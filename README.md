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

Cada pacote com testes de integração sobe um `postgres:16-alpine` próprio no `TestMain` e aplica as mesmas migrations da API. Cada teste começa com o banco limpo, mantendo só `terminals`, que é tabela de referência, e cria os próprios dados com as fixtures de `internal/testutil`. Os testes que dependem do seed o recarregam com `testutil.Reseed`.

O testcontainers-go não lê o contexto do Docker CLI. Por isso o `make test` usa o `DOCKER_HOST` do ambiente ou, se ele estiver vazio, o endereço do contexto ativo (OrbStack, Colima). Para rodar `go test ./...` direto nesses ambientes, exporte antes:

```bash
export DOCKER_HOST="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
```

## Decisões

| ID | Decisão | Alternativa considerada |
| --- | --- | --- |
| D23 | `GET /healthz` responde 503 `database_unavailable` quando o ping no banco falha, com timeout de 2s. | 500, que sinaliza erro do serviço e não indisponibilidade de dependência. |
| D24 | `updated_at` é truncado para microssegundos, a precisão do `timestamptz`. Reenviar o mesmo valor com nanossegundos continua `same_version`. | Comparar com a precisão recebida, o que faria todo reenvio virar `updated`. |
| D25 | Erro inesperado no meio de um lote responde 500 genérico (`internal_error`) e loga o detalhe. Os itens anteriores já estão gravados, cada um na sua transação (D10), e reenviar o lote é seguro porque o sync é idempotente. | Desfazer o lote inteiro, o que contradiz D10. |
| D26 | Corpo do sync: `{"trips": []}` responde 200 com zeros. JSON malformado, `trips` ausente ou `null`, tipo errado em qualquer item, dado depois do JSON ou corpo acima de 2 MiB → 400 `invalid_body`. Mais de 1000 itens → 400 `too_many_trips`. | Tipo errado como `failed` só daquele item; 413 para corpo grande, status fora da tabela de erros. |
