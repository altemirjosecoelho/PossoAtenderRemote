// PossoAtenderRemoteHelper.exe — auxiliar do PossoAtenderRemote. Subcomandos:
//
//	install  --source PASTA [--key CHAVE] [--result ARQUIVO]   (chamado pelo instalador)
//	activate --key CHAVE [--result ARQUIVO]                    (liga o modo técnico)
//	check    [--force]                                         (tarefa agendada)
//	version
//
// Precisa de administrador. O detalhe técnico vai para
// %ProgramData%\PossoAtenderRemote\helper.log; --result recebe um arquivo INI
// (UTF-16) que o instalador lê para montar a última tela.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/altemirjosecoelho/PossoAtenderRemote/helper/internal/par"
)

// Version e APIURL são injetadas no build (-X main.Version=... -X main.APIURL=...).
var (
	Version = "dev"
	APIURL  = ""
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: PossoAtenderRemoteHelper <install|activate|check|version> [opções]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "install":
		os.Exit(cmdInstall(os.Args[2:]))
	case "activate":
		os.Exit(cmdActivate(os.Args[2:]))
	case "check":
		os.Exit(cmdCheck(os.Args[2:]))
	case "version":
		fmt.Println(Version)
	default:
		fmt.Fprintf(os.Stderr, "subcomando desconhecido: %s\n", os.Args[1])
		os.Exit(2)
	}
}

func newEnv(server string) (par.Env, func()) {
	paths := par.DefaultPaths()
	_ = os.MkdirAll(paths.StateDir, 0o755)
	var log io.Writer = io.Discard
	closeLog := func() {}
	if f, err := os.OpenFile(paths.LogFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		log = f
		closeLog = func() { f.Close() }
	}
	// --server (testes) > endereço que o servidor mandou usar > endereço do build
	client := par.NewClient(APIURL)
	if server != "" {
		client = par.NewClient(server)
	} else if moved := par.NormalizeServerURL(par.LoadState(paths).ServerURL); moved != "" {
		client = par.NewClient(moved)
		client.Fallback = par.NewClient(APIURL).BaseURL
	}
	return par.Env{
		Runner:  par.ExecRunner{},
		Paths:   paths,
		Server:  client,
		Sleep:   time.Sleep,
		Now:     time.Now,
		Version: Version,
		Logf: func(format string, args ...any) {
			fmt.Fprintf(log, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
		},
	}, closeLog
}

// writeResult grava um INI em UTF-16 com BOM (o que a API de INI do Windows lê com acentos).
func writeResult(path string, values map[string]string) {
	if path == "" {
		return
	}
	var b strings.Builder
	b.WriteString("[result]\r\n")
	for k, v := range values {
		v = strings.NewReplacer("\r", " ", "\n", " ").Replace(v)
		b.WriteString(k + "=" + v + "\r\n")
	}
	units := utf16.Encode([]rune(b.String()))
	raw := make([]byte, 2+2*len(units))
	raw[0], raw[1] = 0xFF, 0xFE
	for i, u := range units {
		binary.LittleEndian.PutUint16(raw[2+2*i:], u)
	}
	_ = os.WriteFile(path, raw, 0o644)
}

func flag01(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func cmdInstall(args []string) int {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	source := fs.String("source", "", "pasta com o programa extraído")
	key := fs.String("key", "", "chave de técnico (opcional)")
	result := fs.String("result", "", "arquivo INI com o resultado")
	server := fs.String("server", "", "URL do backend (por omissão, a do build)")
	_ = fs.Parse(args)

	env, closeLog := newEnv(*server)
	defer closeLog()
	env.Logf("PossoAtenderRemoteHelper %s — instalação", Version)
	self, _ := os.Executable()

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	res, err := par.Install(ctx, env, par.InstallParams{
		SourceDir:    *source,
		HelperSource: self,
		Key:          strings.TrimSpace(*key),
	})
	if err != nil {
		env.Logf("falha: %v", err)
		writeResult(*result, map[string]string{"ok": "0", "message": par.UserMessage(err)})
		return 1
	}
	env.Logf("concluído: id=%q registado=%v técnico=%v", res.ID, res.Registered, res.Technician)
	writeResult(*result, map[string]string{
		"ok":         "1",
		"id":         res.ID,
		"registered": flag01(res.Registered),
		"technician": flag01(res.Technician),
		"message":    res.Message,
	})
	return 0
}

func cmdActivate(args []string) int {
	fs := flag.NewFlagSet("activate", flag.ExitOnError)
	key := fs.String("key", "", "chave de técnico")
	keepPID := fs.Int("keep-pid", 0, "processo do programa a não fechar no reinício (quem pediu a ativação)")
	result := fs.String("result", "", "arquivo INI com o resultado")
	server := fs.String("server", "", "URL do backend (por omissão, a do build)")
	_ = fs.Parse(args)

	env, closeLog := newEnv(*server)
	defer closeLog()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	state := par.LoadState(env.Paths)
	if state.RustdeskID == "" {
		state.RustdeskID = par.ReadID(ctx, env, 1)
	}
	if err := par.Activate(ctx, env, &state, *key, *keepPID); err != nil {
		env.Logf("ativação falhou: %v", err)
		fmt.Fprintln(os.Stderr, par.UserMessage(err))
		writeResult(*result, map[string]string{"ok": "0", "message": par.UserMessage(err)})
		return 1
	}
	fmt.Println("Modo técnico ativado.")
	writeResult(*result, map[string]string{"ok": "1", "technician": "1"})
	return 0
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	force := fs.Bool("force", false, "fala com o servidor mesmo dentro do intervalo")
	server := fs.String("server", "", "URL do backend (por omissão, a do build)")
	_ = fs.Parse(args)

	env, closeLog := newEnv(*server)
	defer closeLog()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	par.Check(ctx, env, *force)
	return 0
}
