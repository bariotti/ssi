// Package service concentra as regras de negócio: o funil único de escrita,
// o fluxo maker-checker (manual) e a ingestão MT671 (automática).
package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ssi/internal/model"
	"ssi/internal/mt670"
	"ssi/internal/mt671"
	"ssi/internal/repository"
)

type Service struct{ repo *repository.Repo }

func New(repo *repository.Repo) *Service { return &Service{repo: repo} }

// ---- Consulta (itens 2/3) ----

func (s *Service) Consultar(bic, moeda, produto, eq3 string, semEQ3, incluirInativas bool) ([]model.SSI, error) {
	return s.repo.Consultar(bic, moeda, produto, eq3, semEQ3, incluirInativas)
}
func (s *Service) Obter(id int64) (*model.SSI, error)      { return s.repo.ObterPorID(id) }
func (s *Service) Resumo() (map[string]int, error)         { return s.repo.Resumo() }

// Backup grava um snapshot do banco em backups/ssi-<timestamp>.db e devolve o
// caminho. Ação administrativa (auditada). O diretório é criado se faltar.
func (s *Service) Backup(ator string) (string, error) {
	if ator == "" {
		return "", model.ErrCampo("informe o usuário")
	}
	dir := "backups"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	nome := fmt.Sprintf("ssi-%s.db", time.Now().UTC().Format("20060102-150405"))
	destino := filepath.Join(dir, nome)
	if err := s.repo.Backup(destino); err != nil {
		return "", err
	}
	s.audit(ator, "backup.gerado", nil, destino, nil)
	return destino, nil
}
func (s *Service) Versoes(id int64) ([]model.Versao, error) { return s.repo.ListarVersoes(id) }
func (s *Service) Auditoria(limite int) ([]model.EventoAuditoria, error) {
	return s.repo.ListarAuditoria(limite)
}

// VerificarAuditoria recomputa a cadeia de hashes da trilha (prova de não-adulteração).
func (s *Service) VerificarAuditoria() (map[string]any, error) {
	ok, bad, err := s.repo.VerificarAuditoria()
	if err != nil {
		return nil, err
	}
	return map[string]any{"integra": ok, "evento_adulterado": bad}, nil
}
func (s *Service) ListarSolicitacoes(status string) ([]model.Solicitacao, error) {
	return s.repo.ListarSolicitacoes(status)
}

// ChaveInfo diz quais preferências já existem (ocupadas) e quais faltam (livres)
// para uma chave forte — guia e critica o cadastro manual na UI.
func (s *Service) ChaveInfo(bic, moeda string, produtos []string) (map[string]any, error) {
	produtos = model.NormalizarProdutos(produtos)
	ocupadas, err := s.repo.PreferenciasDaChave(bic, moeda, strings.Join(produtos, ","))
	if err != nil {
		return nil, err
	}
	ocup := map[string]bool{}
	for _, p := range ocupadas {
		ocup[p] = true
	}
	livres := []string{}
	for _, p := range model.Preferencias {
		if !ocup[p.Codigo] {
			livres = append(livres, p.Codigo)
		}
	}
	return map[string]any{"ocupadas": ocupadas, "livres": livres, "produtos": produtos}, nil
}

// ---- Triagem de sanções / embargo (RN-013) ----

// bicsDaSSI coleta os BICs (95P) envolvidos na SSI, para triagem.
func bicsDaSSI(s model.SSI) []string {
	bics := []string{s.BIC, s.Banqueiro.BIC, s.Beneficiario.BIC}
	for _, it := range s.Intermediarios {
		bics = append(bics, it.BIC)
	}
	return bics
}

// triagemSancao devolve erro de domínio se algum BIC da SSI estiver em restrição.
func (s *Service) triagemSancao(ssi model.SSI) error {
	bic, motivo, err := s.repo.TriagemBICs(bicsDaSSI(ssi))
	if err != nil {
		return err
	}
	if bic != "" {
		msg := "BIC " + bic + " está em lista de restrição (sanções/embargo)"
		if motivo != "" {
			msg += ": " + motivo
		}
		return model.ErrCampo(msg)
	}
	return nil
}

// ListarSancoes / BloquearBIC / DesbloquearBIC administram a lista de restrição.
func (s *Service) ListarSancoes() ([]model.BICBloqueado, error) { return s.repo.ListarBICsBloqueados() }
func (s *Service) BloquearBIC(bic, motivo, ator string) error {
	if ator == "" {
		return model.ErrCampo("informe o usuário (X-Usuario)")
	}
	if err := s.repo.BloquearBIC(bic, motivo, ator); err != nil {
		return err
	}
	s.audit(ator, "sancao.bloqueada", nil, strings.ToUpper(strings.TrimSpace(bic))+" "+motivo, nil)
	return nil
}
func (s *Service) DesbloquearBIC(bic, ator string) error {
	if ator == "" {
		return model.ErrCampo("informe o usuário (X-Usuario)")
	}
	if err := s.repo.DesbloquearBIC(bic); err != nil {
		return err
	}
	s.audit(ator, "sancao.liberada", nil, strings.ToUpper(strings.TrimSpace(bic)), nil)
	return nil
}

// ---- Maker-checker (manual) ----

// SolicitarCriar/Alterar/Excluir criam uma solicitação pendente (não gravam a SSI ainda).

func (s *Service) SolicitarCriar(payload model.SSI, maker string) (int64, error) {
	if maker == "" {
		return 0, model.ErrCampo("informe o usuário (X-Usuario)")
	}
	payload.ID = 0
	payload.Normalizar()
	if err := payload.Validar(); err != nil {
		return 0, err
	}
	if err := s.triagemSancao(payload); err != nil {
		return 0, err
	}
	if msg, err := s.repo.ConflitoEQ3(payload.BIC, payload.EQ3, 0); err != nil {
		return 0, err
	} else if msg != "" {
		return 0, model.ErrCampo(msg)
	}
	// Crítica de chave forte: a mesma (BIC/moeda/produtos) não repete preferência (:22F::PREF).
	ocupadas, err := s.repo.PreferenciasDaChave(payload.BIC, payload.Moeda, strings.Join(payload.Produtos, ","))
	if err != nil {
		return 0, err
	}
	for _, p := range ocupadas {
		if p == payload.Preferencia {
			return 0, model.ErrCampo(fmt.Sprintf("já existe uma SSI %s para esta chave forte (%s/%s/%s). Use outra preferência ou edite a existente.",
				payload.Preferencia, payload.BIC, payload.Moeda, strings.Join(payload.Produtos, ",")))
		}
	}
	id, err := s.repo.CriarSolicitacao(model.Solicitacao{Operacao: model.OpCriar, Payload: payload, Maker: maker})
	if err != nil {
		return 0, err
	}
	s.audit(maker, "solicitacao.criada", nil, fmt.Sprintf("criar %s/%s/%s", payload.BIC, payload.Moeda, strings.Join(payload.Produtos, ",")), payload)
	return id, nil
}

func (s *Service) SolicitarAlterar(id int64, payload model.SSI, maker string) (int64, error) {
	if maker == "" {
		return 0, model.ErrCampo("informe o usuário (X-Usuario)")
	}
	if _, err := s.repo.ObterPorID(id); err != nil {
		return 0, err
	}
	payload.ID = id
	payload.Normalizar()
	if err := payload.Validar(); err != nil {
		return 0, err
	}
	if err := s.triagemSancao(payload); err != nil {
		return 0, err
	}
	if msg, err := s.repo.ConflitoEQ3(payload.BIC, payload.EQ3, id); err != nil {
		return 0, err
	} else if msg != "" {
		return 0, model.ErrCampo(msg)
	}
	solicID, err := s.repo.CriarSolicitacao(model.Solicitacao{Operacao: model.OpAlterar, SSIID: &id, Payload: payload, Maker: maker})
	if err != nil {
		return 0, err
	}
	s.audit(maker, "solicitacao.criada", &id, "alterar", payload)
	return solicID, nil
}

func (s *Service) SolicitarExcluir(id int64, maker string) (int64, error) {
	if maker == "" {
		return 0, model.ErrCampo("informe o usuário (X-Usuario)")
	}
	atual, err := s.repo.ObterPorID(id)
	if err != nil {
		return 0, err
	}
	solicID, err := s.repo.CriarSolicitacao(model.Solicitacao{Operacao: model.OpExcluir, SSIID: &id, Payload: *atual, Maker: maker})
	if err != nil {
		return 0, err
	}
	s.audit(maker, "solicitacao.criada", &id, "excluir", *atual)
	return solicID, nil
}

// Aprovar aplica a operação da solicitação. RN-003: checker != maker.
func (s *Service) Aprovar(solicID int64, checker string) error {
	if checker == "" {
		return model.ErrCampo("informe o usuário (X-Usuario)")
	}
	sol, err := s.repo.ObterSolicitacao(solicID)
	if err != nil {
		return err
	}
	if sol.Status != model.SolicPendente {
		return fmt.Errorf("solicitação %d não está pendente", solicID)
	}
	if sol.Maker == checker {
		return model.ErrCampo("maker-checker: o aprovador deve ser diferente do solicitante")
	}

	switch sol.Operacao {
	case model.OpCriar, model.OpAlterar:
		saved, err := s.repo.Salvar(sol.Payload, model.OrigemManual, "", checker)
		if err != nil {
			return err
		}
		if err := s.repo.DecidirSolicitacao(solicID, model.SolicAprovada, checker, ""); err != nil {
			return err
		}
		acao := "ssi.criada"
		if sol.Operacao == model.OpAlterar {
			acao = "ssi.alterada"
		}
		s.audit(checker, acao, &saved.ID, "aprovada por "+checker, *saved)
	case model.OpExcluir:
		if sol.SSIID == nil {
			return model.ErrCampo("solicitação de exclusão sem alvo")
		}
		if err := s.repo.ExcluirPorID(*sol.SSIID); err != nil {
			return err
		}
		if err := s.repo.DecidirSolicitacao(solicID, model.SolicAprovada, checker, ""); err != nil {
			return err
		}
		s.audit(checker, "ssi.excluida", sol.SSIID, "aprovada por "+checker, sol.Payload)
	default:
		return fmt.Errorf("operação desconhecida: %s", sol.Operacao)
	}
	s.audit(checker, "solicitacao.aprovada", sol.SSIID, fmt.Sprintf("solic %d (%s)", solicID, sol.Operacao), nil)
	return nil
}

func (s *Service) Rejeitar(solicID int64, checker, motivo string) error {
	if checker == "" {
		return model.ErrCampo("informe o usuário (X-Usuario)")
	}
	sol, err := s.repo.ObterSolicitacao(solicID)
	if err != nil {
		return err
	}
	if sol.Maker == checker {
		return model.ErrCampo("maker-checker: o rejeitador deve ser diferente do solicitante")
	}
	if err := s.repo.DecidirSolicitacao(solicID, model.SolicRejeitada, checker, motivo); err != nil {
		return err
	}
	s.audit(checker, "solicitacao.rejeitada", sol.SSIID, fmt.Sprintf("solic %d: %s", solicID, motivo), nil)
	return nil
}

// ---- Ingestão MT671 (item 1: aplica direto, versiona, audita — RN-004) ----

// ImportarMT671JSON exercita o FUNIL hoje: recebe SSIs já normalizadas (como o
// parser do item 1 produzirá) e aplica direto, com origem MT671.
func (s *Service) ImportarMT671JSON(ref string, ssis []model.SSI, ator string) ([]model.SSI, error) {
	if ator == "" {
		ator = "MT671"
	}
	if err := s.conferirIdempotencia(ref, ator); err != nil {
		return nil, err
	}
	bruto, _ := json.Marshal(map[string]any{"ref_mensagem": ref, "ssis": ssis})
	msgID, _ := s.repo.SalvarMensagemBruta(ref, string(bruto), "MT671-JSON")
	return s.aplicarMT671(ref, ssis, ator, msgID)
}

// ImportarMT671Texto parseia a MT671, arquiva a original e grava as SSIs. Honra a
// função :23G: (NEWM aplica; CANC inativa) e a idempotência pela referência SEME.
func (s *Service) ImportarMT671Texto(texto, ator string) ([]model.SSI, error) {
	if ator == "" {
		ator = "MT671"
	}
	res, err := mt671.Parse(texto)
	if err != nil {
		return nil, err
	}
	if res.Subfuncao == "DUPL" || res.Subfuncao == "CODU" {
		s.audit(ator, "mt671.duplicada", nil, "ref "+res.RefMensagem+" marcada "+res.Subfuncao+" — ignorada", nil)
		return nil, model.ErrCampo("mensagem MT671 marcada como duplicata (" + res.Subfuncao + ") — ignorada")
	}
	if err := s.conferirIdempotencia(res.RefMensagem, ator); err != nil {
		return nil, err
	}
	// Proveniência (autoridade do emissor): registra remetente (bloco 1) e função.
	s.audit(ator, "mt671.recebida", nil,
		fmt.Sprintf("ref %s, função %s, remetente %s", res.RefMensagem, ou(res.Funcao, "NEWM"), ou(res.Remetente, "?")), nil)
	msgID, _ := s.repo.SalvarMensagemBruta(res.RefMensagem, texto, "MT671")
	if res.Funcao == model.FuncCANC {
		return s.cancelarMT671(res.RefMensagem, res.SSIs, ator, msgID)
	}
	return s.aplicarMT671(res.RefMensagem, res.SSIs, ator, msgID)
}

// conferirIdempotencia barra o reprocessamento de uma mensagem já arquivada (mesma SEME).
func (s *Service) conferirIdempotencia(ref, ator string) error {
	dup, err := s.repo.RefMT671JaProcessada(ref)
	if err != nil {
		return err
	}
	if dup {
		s.audit(ator, "mt671.duplicada", nil, "ref "+ref+" já processada — ignorada", nil)
		return model.ErrCampo("mensagem MT671 com referência " + ref + " já foi processada (duplicada)")
	}
	return nil
}

// cancelarMT671 (:23G:CANC) inativa as SSIs cujas chaves vierem na mensagem.
func (s *Service) cancelarMT671(ref string, ssis []model.SSI, ator string, msgID int64) ([]model.SSI, error) {
	var out []model.SSI
	for _, in := range ssis {
		chk := in
		chk.Normalizar()
		produtos := strings.Join(chk.Produtos, ",")
		if nostro, err := s.repo.ChaveEhNostro(chk.BIC, chk.Moeda, produtos, chk.Preferencia); err != nil {
			return out, err
		} else if nostro {
			s.audit(ator, "mt671.bloqueada.nostro", nil,
				fmt.Sprintf("MT671 CANC (ref %s) tentou cancelar SSI NOSTRO %s/%s/%s — rejeitado", ref, chk.BIC, chk.Moeda, produtos), in)
			continue
		}
		atual, err := s.repo.ObterPorChave(chk.BIC, chk.Moeda, produtos, chk.Preferencia)
		if err != nil {
			s.audit(ator, "mt671.cancel.semssi", nil,
				fmt.Sprintf("CANC sem SSI correspondente: %s/%s/%s (ref %s)", chk.BIC, chk.Moeda, produtos, ref), in)
			continue
		}
		atual.Status = model.SSIInativa
		saved, err := s.repo.Salvar(*atual, model.OrigemMT671, ref, ator)
		if err != nil {
			return out, err
		}
		if msgID > 0 {
			s.repo.VincularMensagem(saved.ID, msgID)
		}
		s.audit(ator, "mt671.ssi.cancelada", &saved.ID, "ref "+ref, *saved)
		out = append(out, *saved)
	}
	s.audit(ator, "mt671.importada", nil, fmt.Sprintf("CANC: %d SSI(s) inativada(s), ref %s", len(out), ref), nil)
	return out, nil
}

// PreviewMT671 só traduz a mensagem (não grava) — alimenta a tela de importação.
func (s *Service) PreviewMT671(texto string) (mt671.Resultado, error) {
	return mt671.Parse(texto)
}

// MensagemDaSSI devolve a MT671 original de uma SSI (nil se cadastro manual).
func (s *Service) MensagemDaSSI(id int64) (*model.MensagemBruta, error) {
	return s.repo.MensagemDaSSI(id)
}

func (s *Service) aplicarMT671(ref string, ssis []model.SSI, ator string, msgID int64) ([]model.SSI, error) {
	if len(ssis) == 0 {
		return nil, model.ErrCampo("nenhuma SSI na mensagem")
	}
	var out []model.SSI
	var bloqueadas, sancionadas int
	for _, in := range ssis {
		in.ID = 0 // MT671 casa pela chave natural (RN-007)
		// Nunca deixar uma MT671 externa sobrescrever uma SSI NOSTRO (nossa): a
		// chave casaria, mas a instrução é nossa. Rejeita o item e alerta a mesa.
		chk := in
		chk.Normalizar()
		if nostro, err := s.repo.ChaveEhNostro(chk.BIC, chk.Moeda, strings.Join(chk.Produtos, ","), chk.Preferencia); err != nil {
			return out, err
		} else if nostro {
			bloqueadas++
			det := fmt.Sprintf("MT671 (ref %s) tentou alterar SSI NOSTRO %s/%s/%s/%s — item rejeitado",
				ref, chk.BIC, chk.Moeda, strings.Join(chk.Produtos, ","), chk.Preferencia)
			s.audit(ator, "mt671.bloqueada.nostro", nil, det, in)
			s.alerta("mt671.nostro", det, ref)
			continue
		}
		// Triagem de sanções: SSI com BIC restrito não é aplicada; alerta a mesa.
		if err := s.triagemSancao(chk); err != nil {
			sancionadas++
			s.audit(ator, "mt671.bloqueada.sancao", nil, err.Error()+" (ref "+ref+")", in)
			s.alerta("sancao", err.Error()+" — MT671 ref "+ref+" rejeitada", ref)
			continue
		}
		in.Tipo = model.SSIVostro // toda SSI recebida por MT671 é VOSTRO (contraparte)
		saved, err := s.repo.Salvar(in, model.OrigemMT671, ref, ator)
		if err != nil {
			return out, fmt.Errorf("%s/%s/%s: %w", in.BIC, in.Moeda, strings.Join(in.Produtos, ","), err)
		}
		if msgID > 0 {
			s.repo.VincularMensagem(saved.ID, msgID)
		}
		s.audit(ator, "mt671.ssi.aplicada", &saved.ID, "ref "+ref, *saved)
		out = append(out, *saved)
	}
	if bloqueadas > 0 {
		s.audit(ator, "mt671.bloqueios", nil,
			fmt.Sprintf("%d item(ns) ignorado(s) por casar com SSI NOSTRO (ref %s)", bloqueadas, ref), nil)
	}
	if sancionadas > 0 {
		s.audit(ator, "mt671.bloqueios", nil,
			fmt.Sprintf("%d item(ns) ignorado(s) por triagem de sanções (ref %s)", sancionadas, ref), nil)
	}
	s.audit(ator, "mt671.importada", nil, fmt.Sprintf("%d aplicada(s), %d NOSTRO-bloqueada(s), %d sancionada(s), ref %s", len(out), bloqueadas, sancionadas, ref), nil)
	return out, nil
}

// ---- Nostro / MT670 (RN-011) ----

// MT670Pendentes lista as SSIs NOSTRO que aguardam geração/envio de MT670.
func (s *Service) MT670Pendentes() ([]model.SSI, error) {
	return s.repo.ListarMT670Pendentes()
}

// GerarMT670 monta a MT670 de uma SSI NOSTRO, valida o domínio, arquiva no
// cadastro da SSI e zera a pendência. Ação de usuário único (auditada) — a
// mudança na SSI já passou por maker-checker. A função (:23G:) vem de `acao`:
// ""/"nova" => NEWM; "reconfirmar" => RECO; "cancelar" (ou SSI inativa) => CANC.
func (s *Service) GerarMT670(id int64, ator, acao string) (*model.MensagemBruta, error) {
	if ator == "" {
		return nil, model.ErrCampo("informe o usuário (X-Usuario)")
	}
	ssi, err := s.repo.ObterPorID(id)
	if err != nil {
		return nil, err
	}
	if ssi.Tipo != model.SSINostro {
		return nil, model.ErrCampo("MT670 só se aplica a SSI do tipo NOSTRO")
	}
	if err := s.triagemSancao(*ssi); err != nil {
		return nil, model.ErrCampo("não é possível notificar o mercado: " + err.Error())
	}
	if err := mt670.Validar(*ssi); err != nil {
		return nil, err
	}
	funcao := funcaoMT670(acao, ssi.Status)
	texto, ref := mt670.Gerar(*ssi, funcao)
	msgID, err := s.repo.SalvarMensagemBruta(ref, texto, "MT670")
	if err != nil {
		return nil, err
	}
	quando := time.Now().UTC().Format(time.RFC3339)
	if err := s.repo.MarcarMT670Enviada(ssi.ID, msgID, quando); err != nil {
		return nil, err
	}
	s.audit(ator, "mt670.gerada", &ssi.ID, fmt.Sprintf("ref %s, função %s", ref, funcao),
		map[string]any{"ref_mensagem": ref, "funcao": funcao, "conteudo": texto})
	return &model.MensagemBruta{ID: msgID, Ref: ref, Conteudo: texto, Origem: "MT670"}, nil
}

// funcaoMT670 mapeia a ação da tela para a função :23G: (SSI inativa => CANC).
func funcaoMT670(acao, status string) string {
	switch strings.ToLower(strings.TrimSpace(acao)) {
	case "cancelar":
		return model.FuncCANC
	case "reconfirmar":
		return "RECO"
	}
	if status == model.SSIInativa {
		return model.FuncCANC
	}
	return model.FuncNEWM
}

// ou devolve a se não vazio, senão b (para rótulos de auditoria).
func ou(a, b string) string {
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

func (s *Service) audit(ator, acao string, ssiID *int64, detalhe string, dados any) {
	var raw string
	if dados != nil {
		b, _ := json.Marshal(dados)
		raw = string(b)
	}
	s.repo.Auditar(model.EventoAuditoria{Ator: ator, Acao: acao, SSIID: ssiID, Detalhe: detalhe, Dados: raw})
}
