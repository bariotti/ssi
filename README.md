# SSI — Cadastro de Standing Settlement Instructions de contrapartes

Sistema local (Go + SQLite, executável único) para manter as SSI usadas na liquidação via SWIFT.

- **Item 2** — cadastro manual (consultar/cadastrar/alterar/excluir) com **maker-checker** (4 olhos).
- **Item 3** — **API** de consulta por BIC, BIC+moeda e BIC+moeda+produto.
- **Item 1 (futuro)** — ingestão automática de **MT671**; o funil de escrita já está pronto, falta só o parser.

Veja a especificação normativa em [`docs/especificacao.md`](docs/especificacao.md).

## Rodar

```powershell
go build -o ssi.exe ./cmd/api
./ssi.exe
```

Sobe API + UI em `http://localhost:8080` (porta via `SSI_PORT`). Banco em `ssi.db` (criado na 1ª execução).
Não abrir o navegador automaticamente: `SSI_NO_BROWSER=1`.

## Exemplos de API

```powershell
# Consulta
curl "http://localhost:8080/api/v1/ssi?bic=DEUTDEFF&moeda=EUR&produto=FOEX"

# Solicitar cadastro (maker)
curl -X POST http://localhost:8080/api/v1/ssi -H "X-Usuario: alice" -H "Content-Type: application/json" -d '{"bic":"DEUTDEFF","moeda":"EUR","produtos":["FOEX"],"banqueiro":{"tipo":"95P","bic":"DEUTDEFFXXX","conta":"123456"}}'

# Aprovar (checker != maker)
curl -X POST http://localhost:8080/api/v1/solicitacoes/1/aprovar -H "X-Usuario: bob"

# Ingestão MT671 via JSON (exercita o funil hoje; origem = MT671, aplica direto)
curl -X POST http://localhost:8080/api/v1/ssi/importar-mt671 -H "Content-Type: application/json" -d '{"ref_mensagem":"MT671-0001","ssis":[{"bic":"CHASUS33","moeda":"USD","produtos":["ANYY"],"banqueiro":{"tipo":"95P","bic":"CHASUS33XXX","conta":"999"}}]}'
```
