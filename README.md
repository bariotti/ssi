# SSI — Standing Settlement Instructions

Sistema local (Go + SQLite, **executável único**) para manter as **SSI** (Standing Settlement
Instructions) usadas na liquidação de operações via mensageria **SWIFT MT671/MT670**. Sobe uma
**API REST** e uma **interface web** (SPA embarcada) na mesma porta.

> A especificação normativa (regras de negócio RN-xxx, requisitos funcionais RF-xxx) está em
> [`docs/especificacao.md`](docs/especificacao.md).

---

## Sumário

- [O que o sistema faz](#o-que-o-sistema-faz)
- [Arquitetura e stack](#arquitetura-e-stack)
- [Como rodar](#como-rodar)
- [Acesso e papéis (RBAC)](#acesso-e-papéis-rbac)
- [As telas, uma a uma](#as-telas-uma-a-uma)
  - [1. Login](#1-login)
  - [2. Painel](#2-painel)
  - [3. Consulta](#3-consulta)
  - [4. Nova solicitação](#4-nova-solicitação)
  - [5. Importar MT671](#5-importar-mt671)
  - [6. Pendências EQ3](#6-pendências-eq3)
  - [7. SSI Nostro (MT670)](#7-ssi-nostro-mt670)
  - [8. Solicitações](#8-solicitações)
  - [9. Sanções](#9-sanções)
  - [10. Alertas](#10-alertas)
  - [11. Auditoria](#11-auditoria)
  - [12. Usuários](#12-usuários)
- [Regras de negócio principais](#regras-de-negócio-principais)
- [API REST](#api-rest)
- [Testes](#testes)
- [Notas de segurança](#notas-de-segurança)

---

## O que o sistema faz

Uma **SSI** diz *para onde* e *através de quem* liquidar um pagamento de uma contraparte, para
uma dada combinação de **BIC + moeda + produto** (a chave natural — RN-001). O sistema mantém
essas instruções e as expõe para os demais sistemas consumirem na hora de liquidar.

Há dois tipos de SSI (RN-011):

| Tipo | Significado | Como nasce | Notificação ao mercado |
|------|-------------|-----------|------------------------|
| **VOSTRO** | Instrução **de uma contraparte** | Recebida por **MT671** ou cadastrada manualmente | — |
| **NOSTRO** | Instrução **da nossa própria instituição** | Sempre cadastrada manualmente (nunca chega por MT671) | Ao nascer/mudar, gera uma **MT670** que a SWIFT converte em MT671 para o mercado |

A cadeia de liquidação de cada SSI segue o padrão **Contraparte → Intermediário(s) → Banqueiro →
Beneficiário**, onde cada parte é identificada pelo campo **`:95a`** da MT671 (opções 95P/95Q/95R/95S)
e cada conta pelo **`:97A`**.

---

## Arquitetura e stack

- **Go 1.21**, sem CGO — SQLite puro-Go (`modernc.org/sqlite`).
- **Executável único**: a SPA é embarcada no binário via `//go:embed` (não há build de front separado).
- Camadas: `handler` (HTTP/REST + auth/RBAC + log) → `service` (regras de negócio, maker-checker,
  auditoria) → `repository` (SQLite) → `model` (domínio). Leitura/geração de mensagens em
  `mt671` (parser conforme ISO 15022) e `mt670` (gerador).
- Banco em `ssi.db`, criado na primeira execução (fora do versionamento).

```
cmd/api            → main (sobe API + UI)
internal/
  handler          → rotas REST, autenticação, RBAC, log estruturado
  service          → regras de negócio, maker-checker, auditoria encadeada
  repository       → persistência SQLite
  model            → domínio (SSI, Persona, Solicitacao, Usuario, ...)
  mt671            → parser da MT671 (ISO 15022 / SWIFT Cat 6)
  mt670            → gerador da MT670
  webui            → SPA embarcada (app.html)
docs/              → especificação e imagens
```

---

## Como rodar

```powershell
go build -o ssi.exe ./cmd/api
./ssi.exe
```

Sobe a API + UI em `http://localhost:8080`.

| Variável | Efeito |
|----------|--------|
| `SSI_PORT` | Porta (default `8080`) |
| `SSI_NO_BROWSER=1` | Não abrir o navegador automaticamente |

Banco em `ssi.db` (criado na 1ª execução). `ssi.db` e `ssi.exe` ficam **fora do versionamento**.

---

## Acesso e papéis (RBAC)

Na primeira execução, se não houver nenhum usuário, o sistema cria o **usuário semente**:

- **login:** `admin` · **senha:** `admin` (todos os papéis)

Um **alerta de segurança** é gerado pedindo a troca imediata dessa senha padrão.

A sessão é por **token Bearer** (12h). As rotas sensíveis exigem papéis:

| Papel | Pode |
|-------|------|
| `operador` | Importar MT671, gerar MT670 |
| `maker` | Solicitar cadastro/alteração/exclusão (entra como pendente) |
| `checker` | Aprovar/rejeitar solicitações (≠ do maker — regra dos 4 olhos) |
| `compliance` | Gerir sanções/embargos |
| `admin` | Gerir usuários, backup; engloba todos os papéis |

---

## As telas, uma a uma

> As capturas abaixo usam uma base de demonstração (SSIs importadas por MT671, uma SSI Nostro,
> uma solicitação pendente, um BIC em sanção).

### 1. Login

![Tela de login](docs/img/01-login.jpg)

Porta de entrada. Sem um token válido, nenhuma rota de API protegida responde (HTTP 401). Após
autenticar, o menu superior é montado conforme os papéis do usuário (a aba **Usuários**, por
exemplo, só aparece para administradores).

### 2. Painel

![Painel com contadores da carteira](docs/img/02-painel.jpg)

Visão geral da carteira em **contadores clicáveis** — cada cartão leva à aba correspondente:

- **SSIs ativas**, **Nostro**, **Vostro** — composição da carteira.
- **Pendências EQ3** — SSIs sem identificador corporativo.
- **MT670 a enviar** — SSIs Nostro aguardando notificação ao mercado.
- **Aprovações pendentes** — fila do maker-checker.
- **BICs em sanção** e **Alertas não lidos**.
- **Total (histórico)**.

### 3. Consulta

![Consulta de SSIs em tabela](docs/img/03-consulta.jpg)

Busca as SSIs por **BIC**, **ID EQ3**, **moeda** e **produto** (todos opcionais). A tabela mostra
tipo (badge **VOSTRO/NOSTRO**), EQ3, moeda, produtos, preferência, a **cadeia de liquidação**
completa com contas, a **vigência** (com badges *futura*/*expirada*/*inativa*) e a **origem**
(MANUAL/MT671).

- **Vigência é dado, não filtro**: a consulta e a API retornam todas as SSIs ativas,
  independentemente de `vigente_de`/`vigente_ate`. São os sistemas consumidores que aplicam a
  data de vigência. O checkbox *incluir inativas* traz também as canceladas.
- **Exportação** do conjunto consultado em **CSV** e **JSON** (respeita os filtros).
- Ações por linha: **detalhes** (inclui a mensagem MT671 original, quando houver), **versões**
  (histórico com *diff* campo a campo), **editar** e **excluir** (estas passam pelo maker-checker).

### 4. Nova solicitação

![Formulário de nova solicitação](docs/img/04-nova-solicitacao.jpg)

Cadastro manual de SSI. Entra como **pendente** e só vale após aprovação de um segundo usuário
(4 olhos). O formulário é dividido em **Identificação** (BIC, moeda, produtos, preferência, tipo
VOSTRO/NOSTRO, vigência, EQ3), **Cadeia de liquidação** (banqueiro, até 2 intermediários e
beneficiário — cada parte com opção `:95a` **95P/95Q/95R/95S** e conta `:97A`) e **Observações**.

> O cadastro manual tem **paridade de dados e validação** com o import de MT671: as mesmas opções
> de parte (incluindo `:95S` — ID alternativo), as mesmas personas e o mesmo funil de validação.

### 5. Importar MT671

![Importação e pré-visualização de MT671](docs/img/05-importar-mt671.jpg)

Cola-se a **mensagem MT671** (texto SWIFT) e o sistema a traduz. O **parser é conforme ISO 15022
(SWIFT Cat 6)**: percorre as sequências `16R/16S` (GENL/LINK, SSIDET, **CSHPRTY**, OTHRDET), liga
cada conta `:97A` à parte do seu próprio bloco CSHPRTY e importa a narrativa `:70E`.

A **pré-visualização** mostra, antes de gravar: função (`:23G`), submetente, tipo de atualização,
contato e, por SSI, a cadeia completa (Intermediário 1/2, Banqueiro/ACCW, Beneficiário/BENM) com
suas contas. Confirmada, a SSI é **gravada direto** (a mensagem do emissor é a autoridade — não
passa por 4 olhos) e **versionada**; a mensagem original fica arquivada.

### 6. Pendências EQ3

![Pendências de ID EQ3](docs/img/06-pendencias-eq3.jpg)

Lista as SSIs **sem identificador corporativo (EQ3)**. O EQ3 é uma chave alternativa **1:1 com o
BIC**; aqui você o atribui a cada SSI. A atribuição gera uma solicitação de alteração que **passa
pelos 4 olhos**.

### 7. SSI Nostro (MT670)

![SSIs Nostro pendentes de MT670](docs/img/07-ssi-nostro-mt670.jpg)

Fila das **SSIs Nostro novas/alteradas** que precisam notificar o mercado. Gerar a **MT670** produz
a mensagem (que a SWIFT converte em MT671 para distribuir) e a arquiva. Exemplo de MT670 gerada:

```
{1:F01BANKBRSPAXXX0000000000}{2:I670SWFTXXXXN}
{4:
:16R:GENL
:20C::SEME//MT670-4-20261217111344
:23G:NEWM
:16R:DISPAR
:22H::SSIR//ALLL
:16S:DISPAR
:95P::SUBM//BANKBRSP
:22F::UDTP//CASH
:16S:GENL
:16R:SSIDET
:22H::SSIP//NEWS
:20C::SSIR//SSI-4
:11A::SETT//USD
:98A::EFFD//20261217
:22F::EFFD//OUTS
:22F::MARK//FOEX
:16R:CSHPRTY
:95P::ACCW//CHASUS33XXX
:97A::CASH//OWN-USD-001
:16S:CSHPRTY
:16R:CSHPRTY
:95P::BENM//BANKBRSPXXX
:97A::CASH//OWN-USD-001
:16S:CSHPRTY
:16S:SSIDET
-}
```

### 8. Solicitações

![Solicitações pendentes de aprovação](docs/img/08-solicitacoes.jpg)

Fila do **maker-checker**. Cada solicitação (criar/alterar/excluir) mostra operação, chave,
preferência e quem a abriu (maker), com ações **aprovar**/**rejeitar**. A regra dos 4 olhos impede
que o próprio maker aprove a solicitação que abriu.

### 9. Sanções

![Triagem de sanções / embargo](docs/img/09-sancoes.jpg)

Lista de **BICs restritos** (sanção/embargo). Enquanto um BIC estiver aqui, SSIs que o envolvam
**não são aplicadas**. Gestão restrita ao papel `compliance`.

### 10. Alertas

![Alertas operacionais e de segurança](docs/img/10-alertas.jpg)

Central de **alertas** (MT671 bloqueadas, sanções, eventos operacionais e de segurança). O menu
exibe um **badge** com a contagem de não lidos (atualizado por *polling*). Na imagem, o alerta
semente pedindo a troca da senha padrão `admin`.

### 11. Auditoria

![Trilha de auditoria encadeada por hash](docs/img/11-auditoria.jpg)

**Trilha de auditoria imutável**, encadeada por hash (cada evento referencia o hash do anterior —
SHA-256). Registra logins, importações, solicitações, aprovações, sanções, etc. O botão **Verificar
integridade** confirma que a cadeia não foi adulterada.

### 12. Usuários

![Gestão de usuários e backup](docs/img/12-usuarios.jpg)

Restrita a **administradores**. Cadastro/edição de usuários e atribuição de **papéis**. Na mesma
tela, o **Backup do banco** gera um *snapshot* consistente via `VACUUM INTO`.

---

## Regras de negócio principais

- **Chave natural** (RN-001): BIC + moeda + produto; normalizada em maiúsculas/sem espaços (RN-002).
- **Maker-checker (4 olhos)**: toda mudança **manual** entra pendente e exige aprovação de um
  segundo usuário. O **import de MT671 aplica direto** (RN-004) e versiona.
- **Nostro × Vostro** (RN-011): Nostro só nasce manualmente e dispara MT670; Vostro pode vir por MT671.
- **EQ3 ↔ BIC 1:1**: garantido por validação de conflito; SSIs sem EQ3 ficam na fila de pendências.
- **Sanções**: SSI que envolva BIC restrito não é aplicada.
- **Vigência é dado exposto pela API** — não filtra a consulta; os consumidores aplicam a data.
- **Versionamento**: cada SSI guarda snapshots imutáveis, com *diff* campo a campo entre versões.
- **Auditoria encadeada por hash**: trilha imutável e verificável.

---

## API REST

Base: `/api/v1`. Autenticação por `Authorization: Bearer <token>` (exceto `login` e a UI).

| Método | Rota | Papel | Descrição |
|--------|------|-------|-----------|
| POST | `/login` | — | Autentica; devolve token + papéis |
| POST | `/logout` | auth | Encerra a sessão |
| GET | `/me` | auth | Usuário e papéis da sessão |
| GET | `/dashboard` | auth | Contadores do painel |
| GET | `/ssi?bic=&moeda=&produto=&todos=` | auth | Consulta SSIs |
| POST | `/ssi` | maker | Solicita cadastro (pendente) |
| GET/PUT/DELETE | `/ssi/{id}` | auth / maker | Obter / solicitar alteração / solicitar exclusão |
| GET | `/ssi/{id}/versoes` | auth | Histórico de versões |
| GET | `/ssi/export?formato=csv\|json` | auth | Exporta a consulta |
| POST | `/ssi/importar-mt671` | operador | Importa MT671 (texto SWIFT ou JSON) |
| POST | `/mt671/preview` | auth | Traduz a MT671 sem gravar |
| GET | `/solicitacoes?status=` | auth | Lista solicitações |
| POST | `/solicitacoes/{id}/aprovar\|rejeitar` | checker | Decide uma solicitação |
| GET | `/mt670/pendentes` | auth | SSIs Nostro aguardando MT670 |
| POST | `/mt670/gerar/{id}` | operador | Gera/arquiva a MT670 |
| GET/POST | `/sancoes` `/sancoes/{bic}` | auth / compliance | Lista / bloqueia / remove BIC |
| GET | `/auditoria` · `/auditoria/verificar` | auth | Trilha e verificação de integridade |
| GET/POST | `/usuarios` | admin | Lista / cadastra usuários |
| GET/POST | `/alertas` · `/alertas/{id}/lido` | auth | Alertas e marcação de lido |
| POST | `/backup` | admin | Snapshot consistente do banco |

### Exemplos

```powershell
# Login (devolve o token)
curl -X POST http://localhost:8080/api/v1/login -H "Content-Type: application/json" -d '{"login":"admin","senha":"admin"}'

# Consulta
curl "http://localhost:8080/api/v1/ssi?bic=CHASUS33&moeda=USD&produto=FOEX" -H "Authorization: Bearer <TOKEN>"

# Pré-visualizar uma MT671 (texto SWIFT cru)
curl -X POST http://localhost:8080/api/v1/mt671/preview -H "Authorization: Bearer <TOKEN>" --data-binary @mensagem.txt
```

---

## Testes

```powershell
go build ./...
go vet ./...
go test ./...
```

Cobrem, entre outros: o **parser da MT671** (sequências/campos ISO 15022), a **validação do
domínio** (incl. `:95S`), e os **handlers HTTP** — autenticação (401), RBAC (403 × 202), login,
dashboard, exportação e backup.

---

## Notas de segurança

- O usuário semente `admin`/`admin` é **apenas para o primeiro acesso**; troque a senha (há alerta
  pedindo isso). O banco (`ssi.db`) **não é versionado** — quem clonar e rodar gera o `admin/admin`
  do zero, comportamento esperado em desenvolvimento.
- Senhas são guardadas com **hash + salt**; a sessão usa token Bearer com expiração.
- A trilha de auditoria é **encadeada por hash** e verificável, para rastreabilidade das ações.
