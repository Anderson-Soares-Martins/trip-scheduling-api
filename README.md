# API de escala de viagens

[![CI](https://github.com/Anderson-Soares-Martins/trip-scheduling-api/actions/workflows/ci.yml/badge.svg)](https://github.com/Anderson-Soares-Martins/trip-scheduling-api/actions/workflows/ci.yml)

Serviço em Go e PostgreSQL que recebe viagens do sistema legado, aloca motorista e veículo, gera a escala do dia e exporta um arquivo de largura fixa.

## Como subir

```bash
docker compose up --build
```

A API escuta em `http://localhost:8080`. O banco não publica porta no host, para não colidir com um Postgres local na 5432; para consultá-lo, use `docker compose exec db psql -U scheduling scheduling`. Para zerar o banco: `docker compose down -v`.

| Variável       | Padrão                                                                | Uso                                                                                           |
| -------------- | --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `DATABASE_URL` | `postgres://scheduling:scheduling@db:5432/scheduling?sslmode=disable` | Conexão com o banco                                                                           |
| `HTTP_ADDR`    | `:8080`                                                               | Endereço do servidor                                                                          |
| `MIN_REST`     | `8h`                                                                  | Descanso mínimo do motorista, no formato de `time.ParseDuration`; zero é aceito, negativo não |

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

Outros comandos úteis:

```bash
go test -race -count=20 -run Concurrent ./internal/service   # alocações simultâneas, 20 vezes seguidas
make golden                                                  # regrava internal/httpapi/testdata/schedule_GAR01_20261201.txt
```

Os nomes dos testes citam a decisão que cobrem (`TestAllocateDriverRestBetweenTrips_D06_D07`), então `go test -run D28 ./...` roda os testes de uma decisão.

## Endpoints

Os exemplos usam o seed (`docker compose down -v && docker compose up --build` para voltar a ele). Erros seguem sempre o mesmo envelope: `{"error": {"code", "message", "details"}}`, com `details` só quando há algo a detalhar. Os status são:

- 400 para corpo ou query malformados.
- 404 para rota inexistente (`route_not_found`) ou recurso da URL inexistente, inclusive id em formato que nunca seria aceito.
- 405 `method_not_allowed` para método que a rota não aceita, com o header `Allow`.
- 409 para conflito de estado.
- 422 para corpo bem formado com valores inválidos.
- 500 genérico para o resto.
- 503 no `/healthz` com o banco fora do ar (D23).

### `GET /healthz`

```bash
curl -s localhost:8080/healthz
# 200 {"status":"ok"}   ou 503 database_unavailable (D23)
```

### `POST /sync/trips`

Recebe até 1000 viagens do legado. Horários são locais do terminal, sem offset; `updated_at` tem offset. Cada item é processado na própria transação e tem resultado próprio (D10).

```bash
curl -s -X POST localhost:8080/sync/trips -H 'Content-Type: application/json' -d '{"trips": [
  {"external_id": "V20261201006", "garage_code": "GAR01", "line_code": "L1022", "origin": "GYN", "destination": "BSB",
   "departure": "2026-12-01T14:00:00", "arrival": "2026-12-01T17:30:00", "status": "scheduled", "updated_at": "2026-12-01T09:00:00-03:00"},
  {"external_id": "V20261201002", "garage_code": "GAR01", "line_code": "L1021", "origin": "GYN", "destination": "CBA",
   "departure": "2026-12-01T08:00:00", "arrival": "2026-12-01T21:00:00", "status": "scheduled", "updated_at": "2026-11-30T14:05:00Z"},
  {"external_id": "V20261201007", "garage_code": "GAR01", "line_code": "L1023", "origin": "XYZ", "destination": "GYN",
   "departure": "2026-12-01T10:00:00-03:00", "arrival": "2026-12-01T12:00:00", "status": "scheduled", "updated_at": "2026-12-01T09:00:00-03:00"}
]}'
```

```json
{
  "summary": {
    "received": 3,
    "created": 1,
    "updated": 0,
    "ignored": 1,
    "failed": 1
  },
  "results": [
    { "index": 0, "external_id": "V20261201006", "outcome": "created" },
    {
      "index": 1,
      "external_id": "V20261201002",
      "outcome": "ignored",
      "reason": "same_version"
    },
    {
      "index": 2,
      "external_id": "V20261201007",
      "outcome": "failed",
      "errors": [
        { "field": "origin", "message": "terminal XYZ não existe" },
        {
          "field": "departure",
          "message": "envie o horário local do terminal sem offset, no formato 2006-01-02T15:04:05"
        }
      ]
    }
  ]
}
```

Quando uma atualização remove uma alocação (D11, D12), o item traz `"allocation_removed": true`.

### `POST /trips/{id}/allocate`

`{id}` é o `external_id` (D01).

```bash
curl -s -X POST localhost:8080/trips/V20261201001/allocate -H 'Content-Type: application/json' \
  -d '{"driver_registration": "12345", "vehicle_prefix": "40512"}'
```

```json
{
  "external_id": "V20261201001",
  "line_code": "L1020",
  "origin": { "code": "CBA", "city": "Cuiabá" },
  "destination": { "code": "GYN", "city": "Goiânia" },
  "departure": "2026-12-01T20:00:00-04:00",
  "arrival": "2026-12-02T11:00:00-03:00",
  "status": "scheduled",
  "allocation_status": "allocated",
  "allocation": {
    "driver_registration": "12345",
    "driver_name": "João Silva",
    "vehicle_prefix": "40512"
  }
}
```

O mesmo motorista na V20261201004 (CBA 23:30, que se sobrepõe à V20261201001) responde 409:

```bash
curl -s -X POST localhost:8080/trips/V20261201004/allocate -H 'Content-Type: application/json' \
  -d '{"driver_registration": "12345", "vehicle_prefix": "40513"}'
```

```json
{
  "error": {
    "code": "driver_conflict",
    "message": "motorista 12345 já está em outra viagem nesse horário",
    "details": { "conflicting_trip": "V20261201001" }
  }
}
```

Os outros erros são `vehicle_conflict` e `driver_rest_violation` (409), `trip_cancelled` (409), `trip_not_found` (404), `driver_not_found`, `vehicle_not_found`, `driver_garage_mismatch`, `vehicle_garage_mismatch` e `invalid_body` com formato inválido (422), e `invalid_body` com JSON malformado (400).

### `POST /trips/{id}/cancel`

```bash
curl -s -X POST localhost:8080/trips/V20261201002/cancel
```

```json
{
  "external_id": "V20261201002",
  "line_code": "L1021",
  "origin": { "code": "GYN", "city": "Goiânia" },
  "destination": { "code": "CBA", "city": "Cuiabá" },
  "departure": "2026-12-01T08:00:00-03:00",
  "arrival": "2026-12-01T21:00:00-04:00",
  "status": "cancelled",
  "allocation_status": "cancelled",
  "allocation": null
}
```

Cancelar de novo responde 200 com o mesmo corpo (D13).

### `GET /garages/{code}/daily-schedule?date=AAAA-MM-DD`

```bash
curl -s 'localhost:8080/garages/GAR01/daily-schedule?date=2026-12-01'
```

```json
{
  "garage": "GAR01",
  "date": "2026-12-01",
  "trips": [
    {
      "external_id": "V20261201003",
      "line_code": "L2030",
      "origin": { "code": "BSB", "city": "Brasília" },
      "destination": { "code": "GYN", "city": "Goiânia" },
      "departure": "2026-12-01T06:00:00-03:00",
      "arrival": "2026-12-01T09:30:00-03:00",
      "status": "scheduled",
      "allocation_status": "pending",
      "allocation": null
    },
    "... V20261201002 (cancelada acima), V20261201005 (cancelada no seed), V20261201006 (criada pelo sync), V20261201001 (alocada), V20261201004"
  ]
}
```

Data ausente ou inválida → 400 `invalid_date`; garagem inexistente → 404 `garage_not_found`; dia sem viagens → `"trips": []`.

### `GET /garages/{code}/export?date=AAAA-MM-DD`

```bash
curl -s -OJ 'localhost:8080/garages/GAR01/export?date=2026-12-01'   # salva schedule_GAR01_20261201.txt
```

Depois dos exemplos acima, o arquivo é este (linhas de 80 caracteres, brancos à direita omitidos aqui; o horário de geração no cabeçalho vem do relógio, em UTC):

```text
1GAR01 2026120120261201212938
2000001V20261201003L2030 BSBGYN20261201060020261201093000000000      P
2000002V20261201002L1021 GYNCBA20261201080020261201210000000000      C
2000003V20261201005L1020 CBAGYN20261201100020261202010000000000      C
2000004V20261201006L1022 GYNBSB20261201140020261201173000000000      P
2000005V20261201001L1020 CBAGYN2026120120002026120211000001234540512 A
2000006V20261201004L3040 CBAPVH20261201233020261202213000000000      P
9000006000002000003
```

`Content-Type: text/plain; charset=us-ascii` e `Content-Disposition: attachment; filename="schedule_GAR01_20261201.txt"`. O arquivo de referência do teste (seed com só a V20261201001 alocada e relógio fixo) está em `internal/httpapi/testdata/schedule_GAR01_20261201.txt`.

## Decisões

Ambiguidades do enunciado e escolhas de implementação. D01–D22 foram tomadas no planejamento, antes do código; D23 em diante surgiram durante a implementação. Os testes citam no nome as decisões que cobrem; só a D18, que é de modelagem, não tem teste próprio.

| ID  | Decisão                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Alternativa considerada                                                                                                                           |
| --- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| D01 | O `{id}` das rotas `/trips/{id}/...` é o `external_id`.                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Id interno do banco, que o legado e o despachante não conhecem.                                                                                   |
| D02 | Guardar o instante (`timestamptz`) e o relógio local recebido (`timestamp`). Comparações usam o instante; filtro por dia e exibição usam o local.                                                                                                                                                                                                                                                                                                                                                                     | Guardar só o instante e calcular o dia local com `AT TIME ZONE` em toda consulta.                                                                 |
| D03 | `departure`/`arrival` sem offset são obrigatórios; com offset, o item é rejeitado. Horário inexistente por horário de verão segue a normalização do Go; hoje nenhum terminal tem horário de verão.                                                                                                                                                                                                                                                                                                                    | Aceitar offset quando vier e ignorar o fuso do terminal.                                                                                          |
| D04 | Validar `arrival > departure` sobre os instantes. Ex.: BSB 10:00 → MAO 09:30 é válida (30 min reais).                                                                                                                                                                                                                                                                                                                                                                                                                 | Comparar as strings locais, o que rejeita viagens válidas.                                                                                        |
| D05 | Concorrência garantida por exclusion constraints (`btree_gist`) e `FOR UPDATE` na linha da viagem.                                                                                                                                                                                                                                                                                                                                                                                                                    | `FOR UPDATE` nas linhas de motorista e veículo + checagem na aplicação; ou `SERIALIZABLE` com retry.                                              |
| D06 | O descanso é gravado por alocação em `rest_until = arrival_at + MIN_REST`. Mudar a configuração não reavalia alocações existentes.                                                                                                                                                                                                                                                                                                                                                                                    | Calcular o descanso em tempo de consulta, o que impede usar a constraint.                                                                         |
| D07 | Intervalos semiabertos: descanso de exatamente `MIN_REST` é permitido; o veículo pode partir no instante em que chegou.                                                                                                                                                                                                                                                                                                                                                                                               | Exigir folga estritamente maior.                                                                                                                  |
| D08 | Motorista e veículo precisam ser da mesma garagem da viagem.                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Permitir qualquer garagem (empréstimo entre garagens).                                                                                            |
| D09 | Só `updated_at` estritamente maior sobrescreve. Igual é ignorado, mesmo com conteúdo diferente.                                                                                                                                                                                                                                                                                                                                                                                                                       | Desempatar por conteúdo ou aceitar igual como sobrescrita.                                                                                        |
| D10 | Uma transação por item; resposta 200 com resultado por item; 400 só para corpo inválido; no máximo 1000 itens por lote.                                                                                                                                                                                                                                                                                                                                                                                               | Lote inteiro numa transação com savepoints; status 207 Multi-Status.                                                                              |
| D11 | Sincronização que muda horário, origem, destino ou garagem de uma viagem alocada remove a alocação e avisa no resultado.                                                                                                                                                                                                                                                                                                                                                                                              | Manter a alocação se ela continuar válida e só remover em caso de conflito.                                                                       |
| D12 | Sincronização com `cancelled` libera a alocação. Versão mais nova com `scheduled` reativa uma viagem cancelada, que volta como pendente.                                                                                                                                                                                                                                                                                                                                                                              | Cancelamento como estado final, que nunca é reativado.                                                                                            |
| D13 | Cancelamento local é idempotente e não altera `source_updated_at`; uma versão mais nova do legado prevalece.                                                                                                                                                                                                                                                                                                                                                                                                          | Tratar o cancelamento local como versão nova, o que bloqueia o legado.                                                                            |
| D14 | Escala do dia inclui canceladas; ordem pelo instante de partida, desempate por `external_id`.                                                                                                                                                                                                                                                                                                                                                                                                                         | Ordenar pelo horário local, que mistura fusos.                                                                                                    |
| D15 | Horários da escala em RFC3339 com o offset local (`2026-12-01T20:00:00-04:00`).                                                                                                                                                                                                                                                                                                                                                                                                                                       | Horário local sem offset, que perde informação.                                                                                                   |
| D16 | Toda linha do arquivo termina com `\n`, inclusive o rodapé. Dia sem viagens gera cabeçalho e rodapé com zeros.                                                                                                                                                                                                                                                                                                                                                                                                        | Sem quebra após a última linha; 404 para dia vazio.                                                                                               |
| D17 | Arquivo só em ASCII. Tamanhos validados na entrada; o formatador retorna erro em vez de truncar.                                                                                                                                                                                                                                                                                                                                                                                                                      | Truncar silenciosamente.                                                                                                                          |
| D18 | A alocação fica em colunas de `trips`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Tabela `allocations` separada, com histórico e espaço para dois motoristas por viagem.                                                            |
| D19 | Alocar viagem no passado é permitido.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Bloquear alocação após a partida.                                                                                                                 |
| D20 | Continuidade geográfica (veículo sair de onde chegou) fica fora do escopo.                                                                                                                                                                                                                                                                                                                                                                                                                                            | Exigir origem da próxima = destino da anterior.                                                                                                   |
| D21 | `external_id` repetido no mesmo lote é processado na ordem do array; vence o maior `updated_at`.                                                                                                                                                                                                                                                                                                                                                                                                                      | Rejeitar o lote ou os duplicados.                                                                                                                 |
| D22 | Motorista ou veículo inexistente no corpo → 422; recurso inexistente na URL → 404.                                                                                                                                                                                                                                                                                                                                                                                                                                    | 404 para os dois casos.                                                                                                                           |
| D23 | `GET /healthz` responde 503 `database_unavailable` quando o ping no banco falha, com timeout de 2s.                                                                                                                                                                                                                                                                                                                                                                                                                   | 500, que sinaliza erro do serviço e não indisponibilidade de dependência.                                                                         |
| D24 | `updated_at` é truncado para microssegundos, a precisão do `timestamptz`. Reenviar o mesmo valor com nanossegundos continua `same_version`.                                                                                                                                                                                                                                                                                                                                                                           | Comparar com a precisão recebida, o que faria todo reenvio virar `updated`.                                                                       |
| D25 | Erro inesperado no meio de um lote responde 500 genérico (`internal_error`) e loga o detalhe. Os itens anteriores já estão gravados, cada um na sua transação (D10), e reenviar o lote é seguro porque o sync é idempotente.                                                                                                                                                                                                                                                                                          | Desfazer o lote inteiro, o que contradiz D10.                                                                                                     |
| D26 | Corpo do sync: `{"trips": []}` responde 200 com zeros. JSON malformado, `trips` ausente, `null` ou que não é lista, dado depois do JSON ou corpo acima de 2 MiB → 400 `invalid_body`. Mais de 1000 itens → 400 `too_many_trips`. Item que não é objeto ou campo com tipo errado vira `failed` só daquele item, com erro por campo, e os demais itens seguem, como pede o enunciado; `null` num campo conta como ausente. Item com erro de tipo só passa pelas regras de negócio quando os tipos estiverem certos.     | 400 para o lote inteiro: um item mal formado travaria os válidos em todo reenvio. 413 para corpo grande, status fora da tabela de erros.          |
| D27 | Repetir exatamente a mesma alocação (mesmo motorista, veículo e descanso) responde 200 sem tocar na linha: `allocated_at` e `updated_at` ficam os da primeira vez.                                                                                                                                                                                                                                                                                                                                                    | Regravar a linha a cada repetição, mudando `allocated_at`.                                                                                        |
| D28 | A alocação trava a linha do motorista e depois a do veículo (`FOR NO KEY UPDATE`, sempre nessa ordem) antes do `UPDATE`. As exclusion constraints continuam sendo a garantia (D05); a trava só enfileira alocações simultâneas do mesmo motorista ou veículo. Sem ela, duas inserções conflitantes simultâneas na constraint esperam uma pela outra e o Postgres aborta com deadlock (`40P01`): medido, 9 de 10 alocações concorrentes falharam assim. Um `40P01` residual é repetido até 5 vezes; depois disso, 500. | Só repetir a transação em `40P01`: medido, as 9 perdedoras esgotaram 5 tentativas em 46 s, sempre em deadlock entre si. `SERIALIZABLE` com retry. |
| D29 | `cancelled_at` (cancelamento local ou vindo do sync) e `allocated_at` vêm do relógio injetado no serviço, não do `now()` do banco; `updated_at` continua `now()`. Cancelamento e alocação da mesma viagem passam pela trava da linha da viagem (`FOR UPDATE`) e por isso não se cruzam. `POST /trips/{id}/cancel` ignora o corpo.                                                                                                                                                                                     | `now()` do banco em tudo, o que impede o teste de conferir o valor gravado.                                                                       |
| D30 | Escala e exportação validam a data antes da garagem: data inválida com garagem inexistente responde 400 `invalid_date`. O código da garagem na URL diferencia maiúsculas (`gar01` → 404). A resposta devolve a data normalizada (`AAAA-MM-DD`).                                                                                                                                                                                                                                                                       | Procurar a garagem primeiro (404 antes de 400); aceitar o código em qualquer caixa.                                                               |
| D31 | A exportação monta o arquivo inteiro em memória e só então responde. Se algum valor não couber no layout (D17), a resposta é 500 `internal_error` com o campo no log, nunca um 200 com o arquivo pela metade. Um dia tem poucas centenas de linhas de 81 bytes, então a memória não pesa.                                                                                                                                                                                                                             | Escrever linha a linha direto na resposta (streaming), que já teria mandado o 200 quando o erro aparecesse.                                       |

### Concorrência (D05, D06, D07, D28)

A regra "motorista e veículo não ficam em duas viagens ao mesmo tempo" é garantida pelo banco, não pela aplicação. A constraint `trips_driver_no_overlap` impede que dois intervalos `[partida, rest_until)` do mesmo motorista se sobreponham, e `trips_vehicle_no_overlap` faz o mesmo com `[partida, chegada)` do veículo, as duas com `btree_gist`. Como `rest_until = chegada + MIN_REST` é gravado na própria alocação (D06), o descanso mínimo entra na mesma constraint, nos dois sentidos: a viagem nova não pode começar antes do fim do descanso da anterior, nem terminar sem deixar descanso antes da seguinte. Os intervalos são semiabertos, então descanso de exatamente `MIN_REST` passa e o veículo pode sair no instante em que chegou (D07).

A alocação roda numa transação: trava a viagem (`FOR UPDATE`), depois o motorista e o veículo (`FOR NO KEY UPDATE`, sempre nessa ordem), valida garagem e grava. Duas alocações simultâneas do mesmo motorista ficam em fila na trava; a segunda enxerga a primeira já gravada, viola a constraint e responde 409. A trava foi acrescentada à D05 depois de medir: sem ela, inserções conflitantes simultâneas na constraint entram em deadlock no Postgres e 9 de 10 alocações concorrentes terminavam em `40P01` (D28). A violação (`23P01`) é traduzida pelo nome da constraint em `vehicle_conflict` ou, para o motorista, numa consulta que diz se houve sobreposição real (`driver_conflict`) ou só falta de descanso (`driver_rest_violation`) e qual viagem conflitou. Cancelamento e sincronização também travam a linha da viagem antes de mexer nela. Os testes `Concurrent` disparam 10 alocações ao mesmo tempo e conferem que só uma vence e que o banco termina com uma única viagem por motorista ou veículo.

### Fusos (D02, D03, D04)

O legado manda horários locais sem offset. Cada um é lido no fuso do seu terminal (partida no da origem, chegada no do destino), com o tzdata embutido no binário (`time/tzdata`) para não depender da imagem. Horário com offset é rejeitado em vez de ignorar o fuso do terminal (D03). O banco guarda as duas formas: o instante (`timestamptz`), usado em comparações, constraints e ordenação, e o relógio local recebido (`timestamp`), usado para filtrar o dia da escala sem `AT TIME ZONE` em cada consulta (D02). Por isso uma viagem CBA 23:30 do dia 1 (03:30 UTC do dia 2) está na escala do dia 1, e uma BSB 00:00 do dia 2, que em UTC parte antes dela, está só na do dia 2. A validação `chegada > partida` compara instantes: BSB 10:00 → MAO 09:30 dura 30 minutos e é aceita (D04). Na saída, cada horário volta ao fuso do seu terminal em RFC3339 com offset (D15), e a ordem da escala é pelo instante de partida (D14), não pelo relógio local.

## O que ficou de fora e como eu faria

- **Histórico de alocações (D18).** Uma tabela `allocations` com `trip_id`, motorista, veículo, `rest_until`, `allocated_at`, `released_at` e o motivo da liberação (troca, cancelamento local, sync). As exclusion constraints passam para essa tabela e valem só para as alocações ativas; `trips` deixa de ter as colunas de alocação.
- **Dois motoristas por viagem.** Sai do item anterior: uma linha de `allocations` por motorista, com o papel (titular, revezamento). A constraint por motorista continua igual; o limite de motoristas por viagem fica na aplicação, sob a trava da viagem.
- **Continuidade geográfica (D20).** Na mesma transação da alocação, com o veículo já travado (D28), buscar a viagem anterior do veículo e exigir que o destino dela seja a origem da nova. Não cabe numa constraint porque depende de outra linha; a trava evita a corrida.
- **Lotes grandes assíncronos.** `POST /sync/trips` responderia 202 com um id de lote, os itens iriam para uma fila (tabela com `FOR UPDATE SKIP LOCKED` já resolve no Postgres) e um `GET /sync/batches/{id}` devolveria o mesmo relatório de hoje. O processamento por item já é idempotente (D09, D10), então reprocessar depois de uma queda é seguro.
- **Autenticação e auditoria.** Token por despachante e por integração do legado; `allocated_by` e `cancelled_by` gravados junto (ou no histórico acima) e um log estruturado de quem fez o quê.
- **Manter a alocação quando o horário muda sem conflito (alternativa da D11).** No sync, em vez de remover, recalcular `rest_until` e tentar regravar a alocação num savepoint: se as constraints aceitarem, ela fica; se não, é removida e o resultado avisa, como hoje.
- **Operação.** Métricas (latência por rota, conflitos, deadlocks repetidos), tracing e limite de taxa ficaram de fora do escopo de 4 horas.

## Tempo gasto

Cerca de 2 horas e 30 minutos, mais 1 hora para validar e fazer ajuste, totalizando 3 horas e 30 minutos, contra 4 horas planejadas. Medi só o total, não cada tarefa.

O plano por tarefa era este:

| Tarefa | Entrega                           | Planejado   |
| ------ | --------------------------------- | ----------- |
| T0     | Esqueleto, Docker e health check  | 20 min      |
| T1     | Schema, constraints e seed        | 25 min      |
| T2     | Tempo: parse local, fusos e Clock | 20 min      |
| T3     | Sincronização de viagens          | 45 min      |
| T4     | Alocação com concorrência         | 45 min      |
| T5     | Cancelamento                      | 15 min      |
| T6     | Escala do dia                     | 20 min      |
| T7     | Exportação de largura fixa        | 30 min      |
| T8     | README e revisão final            | 20 min      |
|        | **Total**                         | **240 min** |
