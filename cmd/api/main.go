// Comando ssi: executável único que sobe a API REST + a UI na mesma porta.
package main

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"ssi/internal/db"
	"ssi/internal/handler"
	"ssi/internal/repository"
	"ssi/internal/service"
	"ssi/internal/webui"
)

func main() {
	caminho := env("SSI_DB", "ssi.db")
	conn, err := db.Abrir(caminho)
	if err != nil {
		log.Fatalf("abrir banco (%s): %v", caminho, err)
	}
	defer conn.Close()

	svc := service.New(repository.New(conn))
	if err := svc.GarantirAdminInicial(); err != nil {
		log.Printf("aviso: seed de admin inicial: %v", err)
	}
	h := handler.New(svc, webui.AppHTML)

	porta := env("SSI_PORT", "8080")
	url := "http://localhost:" + porta
	srv := &http.Server{Addr: ":" + porta, Handler: h.Rotas()}

	log.Printf("SSI no ar em %s  (banco: %s)", url, caminho)
	if os.Getenv("SSI_NO_BROWSER") == "" {
		go abrirNavegador(url)
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func abrirNavegador(url string) {
	time.Sleep(400 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
