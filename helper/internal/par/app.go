package par

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Env agrupa o que os passos tocam fora do processo.
type Env struct {
	Runner Runner
	Paths  Paths
	Server Server
	// Sleep e Now permitem aos testes não esperar de verdade.
	Sleep func(d time.Duration)
	Now   func() time.Time
	Logf  func(format string, args ...any)
	// Version é a versão do auxiliar, enviada no registo.
	Version string
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

var (
	idPattern       = regexp.MustCompile(`^\d{6,16}$`)
	configIDPattern = regexp.MustCompile(`(?m)^\s*id\s*=\s*['"](\d{6,16})['"]`)
	guidPattern     = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
)

// ParseID extrai o ID da saída de `--get-id`.
func ParseID(output string) string {
	for _, line := range strings.Split(output, "\n") {
		id := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
		if idPattern.MatchString(id) {
			return id
		}
	}
	return ""
}

// ParseConfigID extrai o ID do arquivo de configuração do serviço.
func ParseConfigID(toml string) string {
	if m := configIDPattern.FindStringSubmatch(toml); m != nil {
		return m[1]
	}
	return ""
}

// ReadID pergunta o ID ao programa e, se ele não responder, lê a configuração
// do serviço. `attempts` cobre o arranque logo após a instalação.
func ReadID(ctx context.Context, env Env, attempts int) string {
	for i := 0; i < attempts; i++ {
		if i > 0 {
			env.Sleep(3 * time.Second)
		}
		out, err := env.Runner.Run(ctx, 10*time.Second, env.Paths.AppExe(), "--get-id")
		if id := ParseID(out); id != "" {
			return id
		}
		if err != nil {
			env.Logf("--get-id sem resposta (%v)", err)
		}
		if raw, err := os.ReadFile(env.Paths.ServiceConfig); err == nil {
			if id := ParseConfigID(string(raw)); id != "" {
				env.Logf("ID lido da configuração do serviço")
				return id
			}
		}
	}
	return ""
}

// MachineID identifica esta instalação do Windows sem expor o MachineGuid.
func MachineID(ctx context.Context, env Env) (string, error) {
	out, err := env.Runner.Run(ctx, 10*time.Second, "reg", "query",
		`HKLM\SOFTWARE\Microsoft\Cryptography`, "/v", "MachineGuid", "/reg:64")
	guid := guidPattern.FindString(out)
	if guid == "" {
		if err == nil {
			err = errors.New("MachineGuid não encontrado")
		}
		return "", err
	}
	sum := sha256.Sum256([]byte("PossoAtenderRemote:" + strings.ToLower(guid)))
	return hex.EncodeToString(sum[:]), nil
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

func osInfo(ctx context.Context, env Env) string {
	out, _ := env.Runner.Run(ctx, 10*time.Second, "cmd", "/c", "ver")
	out = strings.TrimSpace(out)
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

// RestartApp reinicia o serviço e fecha as janelas abertas, para o programa
// reler o custom.txt (o modo é decidido ao iniciar).
func RestartApp(ctx context.Context, env Env) {
	restartApp(ctx, env, 0)
}

// restartApp poupa o processo `keepPID` (a janela que pediu a ativação e
// espera o resultado; ela mesma reabre depois). 0 fecha todos.
func restartApp(ctx context.Context, env Env, keepPID int) {
	run := func(name string, args ...string) {
		if out, err := env.Runner.Run(ctx, 30*time.Second, name, args...); err != nil {
			env.Logf("%s %s: %v %s", name, strings.Join(args, " "), err, out)
		}
	}
	run("sc", "stop", AppName)
	env.Sleep(2 * time.Second)
	if keepPID > 0 {
		run("taskkill", "/F", "/FI", "IMAGENAME eq "+AppName+".exe",
			"/FI", "PID ne "+strconv.Itoa(keepPID))
	} else {
		run("taskkill", "/F", "/IM", AppName+".exe")
	}
	run("sc", "start", AppName)
}

// Register regista o ID no servidor e guarda o token devolvido.
func Register(ctx context.Context, env Env, state *State) error {
	if state.RustdeskID == "" {
		return errors.New("sem ID para registar")
	}
	res, err := env.Server.Register(ctx, RegisterRequest{
		RustdeskID:   state.RustdeskID,
		Hostname:     hostname(),
		OSInfo:       osInfo(ctx, env),
		AppVersion:   env.Version,
		InstallToken: state.InstallToken,
	})
	if err != nil {
		return err
	}
	state.InstallToken = res.InstallToken
	if res.APIURL != "" {
		if next := NormalizeServerURL(res.APIURL); next == "" {
			env.Logf("endereço novo ignorado (inválido): %q", res.APIURL)
		} else if next != state.ServerURL {
			env.Logf("servidor passa a ser %s", next)
			state.ServerURL = next
		}
	}
	return nil
}

func writeCustom(env Env, content string) error {
	return os.WriteFile(env.Paths.CustomTxt(), []byte(content), 0o644)
}

// Activate troca a chave pelo modo técnico, grava o custom.txt e reinicia o
// programa. `keepPID` > 0 poupa esse processo no reinício (ver restartApp).
func Activate(ctx context.Context, env Env, state *State, key string, keepPID int) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return &UserError{"Informe a chave de técnico."}
	}
	if !fileExists(env.Paths.AppExe()) {
		return &UserError{"O PossoAtenderRemote não está instalado neste computador."}
	}
	machine, err := MachineID(ctx, env)
	if err != nil {
		return err
	}
	act, err := env.Server.Activate(ctx, ActivateRequest{
		Key:        key,
		MachineID:  machine,
		RustdeskID: state.RustdeskID,
		Hostname:   hostname(),
	})
	if err != nil {
		return err
	}
	if err := writeCustom(env, act.CustomClient); err != nil {
		return err
	}
	state.ActivationToken = act.Token
	state.CustomClient = act.CustomClient
	state.CompanyName = act.CompanyName
	state.UserName = act.UserName
	state.CheckIntervalHours = act.CheckIntervalHours
	state.OfflineGraceHours = act.OfflineGraceHours
	state.LastOKAt = env.Now()
	state.LastRunAt = env.Now()
	if err := SaveState(env.Paths, *state); err != nil {
		return err
	}
	env.Logf("modo técnico ativado (%s, %s)", act.CompanyName, act.UserName)
	restartApp(ctx, env, keepPID)
	return nil
}

// Deactivate devolve o programa ao modo cliente.
func Deactivate(ctx context.Context, env Env, state *State, reason string) {
	env.Logf("modo técnico desligado: %s", reason)
	state.clearActivation()
	if err := SaveState(env.Paths, *state); err != nil {
		env.Logf("estado não gravado: %v", err)
	}
	if fileExists(env.Paths.CustomTxt()) {
		if err := os.Remove(env.Paths.CustomTxt()); err != nil {
			env.Logf("custom.txt não removido: %v", err)
		}
		RestartApp(ctx, env)
	}
}
