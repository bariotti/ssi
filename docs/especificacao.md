# Especificação — Sistema de SSI de Contrapartes

> Fonte da verdade (SDD). Mudança de comportamento começa aqui (novo/alterado RF/RN) e só então vai ao código.

## 1. Visão

Cadastro e consulta de **SSI (Standing Settlement Instructions)** das contrapartes, usadas na
liquidação financeira via mensageria SWIFT. Três frentes:

- **Item 1 (futuro):** ingestão automática de mensagens **MT671** para criar/alterar SSI.
- **Item 2 (agora):** manutenção manual — consultar, cadastrar, alterar e excluir — sob **maker-checker**.
- **Item 3 (agora):** disponibilização via **API** (consulta por BIC, BIC+moeda, BIC+moeda+produto).

A arquitetura do item 2 foi desenhada para que o item 1 seja apenas "plugar um tradutor": tanto o
cadastro manual quanto o futuro parser de MT671 convergem no **mesmo funil de escrita**
(`UpsertPorChaveNatural`).

## 2. Conceitos

- **SSI:** instrução de liquidação de uma contraparte. **Chave natural = BIC + Moeda + Produto.**
- **Produto / área de mercado:** code word do campo `:22F:` da MT671 (ISO 15022, "Market Area
  Indicator"). Domínio: `ANYY`(todos), `FOEX`(câmbio), `NDLF`, `OPTI`, `DERI`, `MMKT`, `LOAN`, `SECU`,
  `COMM`, `TREA`, `CASH`, `COPA`, `TFIN`, `DOCC`, `COLL`, `GUAR`, `LETT`. `ANYY` = curinga (vale para todos).
  Atenção: o code word de câmbio é `FOEX` (não `FX`) e o curinga é `ANYY` (não `ALL`).
- **Moeda:** sigla de 3 letras do padrão **ISO 4217** (ex.: `USD`, `EUR`, `BRL`). Campo de domínio
  fechado — a UI só oferece os códigos válidos; grava-se somente a sigla, o nome é rótulo.
- **Cadeia de liquidação (CSHPRTY):** Contraparte → até **2 intermediários** (ordenados) → **Banqueiro**
  (Account With Institution). Cada persona é identificada pelo campo **:95a** em uma de três formas:
  **95P** (BIC, 8/11), **95Q** (nome e endereço, até 4×35) ou **95R** (clearing/ABA: scheme ≤8 + código ≤34),
  mais conta **:97A** (≤35) opcional. A contraparte final é o próprio BIC da SSI (chave natural).
- **Origem:** `MANUAL` (digitada por pessoa) ou `MT671` (recebida da contraparte via SWIFT).

## 3. Requisitos funcionais

### Consulta (item 3)
- **RF-001** Consultar SSI por `bic`. Dado um BIC, Quando consulto, Então recebo todas as SSI ativas da contraparte.
- **RF-002** Consultar por `bic` + `moeda`. Então recebo as SSI daquela moeda (todos os produtos).
- **RF-003** Consultar por `bic` + `moeda` + `produto`. Então recebo a SSI do produto; `ALL` entra como fallback
  (ver RN-006).

### Manutenção manual (item 2) — maker-checker
- **RF-010** Solicitar **cadastro** de SSI (cria solicitação `pendente`, não grava a SSI ainda).
- **RF-011** Solicitar **alteração** de SSI existente.
- **RF-012** Solicitar **exclusão** de SSI existente.
- **RF-013** **Aprovar** uma solicitação (por usuário diferente do solicitante) → aplica a operação.
- **RF-014** **Rejeitar** uma solicitação com motivo.
- **RF-015** Listar solicitações por status (`pendente`/`aprovada`/`rejeitada`).

### Ingestão MT671 (item 1 — preparado)
- **RF-020** Importar MT671 **aplica direto** (origem=`MT671`), **versiona** e **audita**, sem aprovação.
- **RF-021** Guardar a **mensagem bruta** recebida (para auditoria e reprocessamento).
- **RF-022** Endpoint `importar-mt671` aceita **JSON** já normalizado e **texto SWIFT**. O parser de texto
  (`mt671.Parse`) está implementado (1ª versão, ADR-009) e há **tela "Importar MT671"**: cola a mensagem,
  pré-visualiza (`POST /api/v1/mt671/preview`) e grava (aplica direto).
- **RF-023** Cada SSI gerada por MT671/JSON guarda a **mensagem original** (`mensagem_bruta_id`), exibida
  na tela de detalhes via `GET /api/v1/ssi/{id}/mensagem`.
- **RF-024** Consulta sem filtro retorna **todas** as SSIs (BIC não é obrigatório). A UI mostra um **grid**
  com ações por linha: **detalhes** (SSI completa + mensagem original), **editar** e **excluir**.
- **RF-025** **Editar** uma SSI reusa o fluxo maker-checker (`PUT /api/v1/ssi/{id}` → alteração pendente).

### Transversais
- **RF-030** Histórico de **versões** por SSI (snapshot a cada alteração, qualquer origem).
- **RF-031** Trilha de **auditoria** global (quem, quando, o quê).
- **RF-040** API REST em JSON para tudo acima.

## 4. Regras de negócio

- **RN-001** Unicidade por chave natural `(bic, moeda, produto)`.
- **RN-002** `bic`, `moeda`, `produto` são normalizados em **MAIÚSCULAS** e sem espaços nas pontas.
- **RN-003** **Maker ≠ Checker** (4 olhos): quem solicitou não pode aprovar/rejeitar a própria solicitação.
- **RN-004** MT671 **não** passa por aprovação (é fonte autoritativa da contraparte).
- **RN-005** Exclusão manual **também** passa por aprovação (maker-checker).
- **RN-006** Produto é **multivalorado** (`:22F:` é repetível): uma SSI cobre um conjunto de market
  areas. A consulta por produto retorna as SSIs que **cobrem** o alvo — por código direto, por família
  (`TREA`⊃{COMM,DERI,FOEX,MMKT,NDLF,OPTI}; `TFIN`⊃{COLL,DOCC,GUAR,LETT}) ou por `ANYY` (todos), com
  match direto antes de cobertura por família/ANYY. A chave natural usa o conjunto canônico (ordenado).
- **RN-012** Combinações inválidas no `:22F:` (usage rules do guia Category 6): `ANYY` não combina com
  outros; uma família não coexiste com seus membros; sem duplicatas; ao menos um. Em `ValidarProdutos`.
- **RN-013** **Chave forte = BIC + moeda + produtos + preferência** (`:22F::PREF`: `PREF`/`ALT1`/`ALT2`).
  A mesma chave forte pode ter até 3 SSIs (uma por preferência). No cadastro **manual**, tentar repetir
  uma preferência já existente para a chave é **criticado** (`ChaveInfo`/`SolicitarCriar`); a **MT671**
  faz upsert por essa chave completa (mesma preferência atualiza; outra preferência cria alternativa).
  A consulta devolve as SSIs da chave ordenadas por preferência (`PREF` primeiro).
- **RN-008** O domínio de produto são os code words do `:22F:` (ver §2), servidos em `GET /api/v1/produtos`.
  A UI oferece só esses valores; o backend não rejeita códigos fora da lista (forward-compat com a MT671).
- **RN-009** Moeda é um código **ISO 4217** (domínio em `GET /api/v1/moedas`): a UI mostra "sigla — nome"
  mas persiste **só a sigla**. Normalizada em maiúsculas (RN-002).
- **RN-010** A cadeia de liquidação (bloco CSHPRTY da MT671) tem como personas a contraparte final, até
  **2 intermediários** e o banqueiro. O máximo de 2 intermediários é validado no backend (`SSI.Validar`)
  e a tela de cadastro adiciona de 1 em 1 até esse limite.
- **RN-011** Cada persona (banqueiro, intermediários e beneficiário) é identificada por :95a numa forma 95P/95Q/95R,
  com limites validados no backend (`Persona.Validar`) e espelhados na UI (`maxlength`): 95P BIC 8/11;
  95Q até 4 linhas de 35; 95R *scheme* ≤8 + código ≤34; conta :97A ≤35.
- **RN-007** Só há no máximo uma SSI por chave natural; reimportação de MT671 da mesma chave **altera** a vigente.

## 5. Requisitos não-funcionais

- **RNF-001** Go + SQLite, **executável único** servindo API + UI na mesma porta; roda **offline**.
- **RNF-002** Autenticação está **fora de escopo** (ambiente local). O "ator" é auto-declarado via header
  `X-Usuario` (fallback query `?ator=`). Quando houver login, basta passar a identidade real por aqui.

## 6. Decisões de arquitetura (ADR)

- **ADR-001** MT671 e cadastro manual convergem num **único funil** de escrita (`UpsertPorChaveNatural`),
  para que o item 1 reaproveite toda a validação/versionamento/auditoria do item 2.
- **ADR-002** MT671 aplica **direto**; manual via **maker-checker** (decisão do usuário, 2026-12-03 — a
  mensagem SWIFT é autoritativa; a digitação humana é o caminho de risco).
- **ADR-003** **Intermediários** modelados como **lista ordenada** (o usuário citou "intermediário(s)").
- **ADR-004** Endpoint `importar-mt671`: `application/json` já exercita o funil ponta a ponta hoje;
  `text/plain` (mensagem SWIFT crua) fica `501 Not Implemented` até o parser do item 1 — a interface
  `mt671.Parse` já é a definitiva.
- **ADR-005** O "produto" são os code words do `:22F:` (Market Area Indicator) da MT671: `FOEX` (não `FX`),
  `ANYY` como curinga (não `ALL`), `DERI`, `SECU`, etc. Domínio numa fonte única em Go
  (`model.Produtos`), servido em `GET /api/v1/produtos`, consumido pelo front e pelo futuro parser.
  Lista conforme referência pública ISO 15022 (iotafinance); **confirmar com o padrão SWIFT do banco**.
- **ADR-006** Moeda é domínio fechado **ISO 4217** (`model.Moedas`, servido em `GET /api/v1/moedas`):
  moedas correntes + metais preciosos + XDR, sem "fund codes" nem códigos descontinuados. Mostra
  "sigla — nome" e grava só a sigla. ISO 4217 é o padrão internacional que define os códigos de moeda.
- **ADR-009** Parser MT671 (`mt671.Parse`) é **pragmático** (lê o formato ISO 15022 por tags, 1 SSI por
  mensagem) e mapeia moeda/produtos/preferência/vigência/personas. A tela de importação mostra um
  **preview editável** antes de gravar. A refinar com uma MT671 real do banco.
- **ADR-008** Preferência (`:22F::PREF`) é um campo da SSI (`PREF`/`ALT1`/`ALT2`) que entra na chave
  natural, permitindo múltiplas SSIs por chave forte com ranking de uso. Domínio em `model.Preferencias`,
  servido em `GET /api/v1/preferencias`; slots de uma chave em `GET /api/v1/ssi/chave`. **A confirmar na
  doc SWIFT oficial:** a pesquisa cravou `PREF`; `ALT1`/`ALT2` e o encaixe do qualificador seguem para
  validação (correção é só troca de rótulo, pois é um domínio único).
- **ADR-007** Personas da cadeia modeladas por um único tipo `Persona` (campo :95a) nas formas
  95P/95Q/95R. `Intermediario` embute `Persona`; o banqueiro é um `Persona`; a contraparte continua
  como BIC (chave natural, consultável pela API). O nome/endereço (95Q) é persistido com as linhas
  unidas por `\n` nas colunas `*_nome`.

## 7. Modelo de dados (resumo)

- `ssi` (chave natural única) + `ssi_intermediario` (cadeia ordenada).
- `ssi_versao` (snapshot por alteração).
- `solicitacao` (maker-checker; payload proposto em JSON).
- `auditoria` (trilha global).
- `mensagem_bruta` (MT671 recebida, para reprocessar).

## 8. API (resumo)

| Método | Rota | Descrição |
|---|---|---|
| GET | `/api/v1/ssi?bic=&moeda=&produto=` | Consulta (RF-001..003) |
| GET | `/api/v1/ssi/{id}` | SSI por id |
| POST | `/api/v1/ssi` | Solicitar cadastro (maker) |
| PUT | `/api/v1/ssi/{id}` | Solicitar alteração (maker) |
| DELETE | `/api/v1/ssi/{id}` | Solicitar exclusão (maker) |
| GET | `/api/v1/solicitacoes?status=` | Listar solicitações |
| POST | `/api/v1/solicitacoes/{id}/aprovar` | Aprovar (checker) |
| POST | `/api/v1/solicitacoes/{id}/rejeitar` | Rejeitar (checker) |
| POST | `/api/v1/ssi/importar-mt671` | Ingestão MT671 (JSON agora; texto = item 1) |
| GET | `/api/v1/ssi/{id}/versoes` | Histórico de versões |
| GET | `/api/v1/auditoria` | Trilha de auditoria |

Ator em todas as rotas de escrita: header `X-Usuario`.
