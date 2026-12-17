package service

import (
	"ssi/internal/model"
)

// ---- Alertas ativos ----

// alerta registra uma notificação ativa para a mesa (além da trilha de auditoria).
func (s *Service) alerta(tipo, mensagem, ssiRef string) {
	s.repo.CriarAlerta(tipo, mensagem, ssiRef)
}

func (s *Service) ListarAlertas(apenasNaoLidos bool) ([]model.Alerta, error) {
	return s.repo.ListarAlertas(apenasNaoLidos, 100)
}
func (s *Service) AlertasNaoLidos() (int, error)      { return s.repo.ContarAlertasNaoLidos() }
func (s *Service) MarcarAlertaLido(id int64) error    { return s.repo.MarcarAlertaLido(id) }

// ---- Autenticação / RBAC ----

// GarantirAdminInicial cria um admin padrão (admin/admin) se não houver usuários,
// para o primeiro acesso. Gera alerta pedindo a troca de senha.
func (s *Service) GarantirAdminInicial() error {
	n, err := s.repo.ContarUsuarios()
	if err != nil || n > 0 {
		return err
	}
	u := model.Usuario{Login: "admin", Nome: "Administrador", Papeis: model.PapeisValidos, Ativo: true}
	if err := s.repo.SalvarUsuario(u, "admin"); err != nil {
		return err
	}
	s.audit("sistema", "usuario.seed", nil, "admin inicial criado (troque a senha)", nil)
	s.alerta("seguranca", "Usuário admin inicial criado com senha padrão 'admin' — troque imediatamente.", "")
	return nil
}

// Login autentica e devolve o usuário (sem segredos).
func (s *Service) Login(login, senha string) (*model.Usuario, error) {
	u, err := s.repo.Autenticar(login, senha)
	if err != nil {
		s.audit(login, "login.falhou", nil, "tentativa de acesso inválida", nil)
		return nil, err
	}
	s.audit(u.Login, "login.ok", nil, "", nil)
	return u, nil
}

// ObterUsuario resolve um login para checagem de papéis (RBAC no handler).
func (s *Service) ObterUsuario(login string) (*model.Usuario, error) {
	return s.repo.ObterUsuario(login)
}

func (s *Service) ListarUsuarios() ([]model.Usuario, error) { return s.repo.ListarUsuarios() }

// SalvarUsuario cria/atualiza um usuário (ação de admin).
func (s *Service) SalvarUsuario(u model.Usuario, senha, ator string) error {
	if err := s.repo.SalvarUsuario(u, senha); err != nil {
		return err
	}
	s.audit(ator, "usuario.salvo", nil, u.Login+" papéis="+joinPapeis(u.Papeis), nil)
	return nil
}

func joinPapeis(ps []string) string {
	out := ""
	for i, p := range model.NormalizarPapeis(ps) {
		if i > 0 {
			out += ","
		}
		out += p
	}
	return out
}
