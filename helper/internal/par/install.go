package par

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// InstallParams vem do instalador.
type InstallParams struct {
	// SourceDir é a pasta com o programa extraído pelo instalador. Ela é
	// copiada inteira para a pasta de instalação — só o programa deve estar nela.
	SourceDir string
	// HelperSource é este executável, para copiar para a pasta de instalação.
	HelperSource string
	// Key é a chave de técnico (vazia = modo cliente).
	Key string
}

// InstallResult é o que o instalador mostra no fim.
type InstallResult struct {
	ID         string
	Registered bool
	Technician bool
	// Message explica o que ficou por fazer (vazia quando tudo correu bem).
	Message string
}

// Install instala o programa em silêncio, regista o ID, agenda a verificação
// e, com chave, ativa o modo técnico. Só é erro se o programa não ficar
// instalado; o resto vai em InstallResult.Message.
func Install(ctx context.Context, env Env, p InstallParams) (*InstallResult, error) {
	src := filepath.Join(p.SourceDir, AppName+".exe")
	if !fileExists(src) {
		return nil, errors.New("programa não encontrado em " + p.SourceDir)
	}
	env.Logf("instalação silenciosa")
	// O programa devolve antes de terminar; a espera abaixo confirma.
	if out, err := env.Runner.Run(ctx, 3*time.Minute, src, "--silent-install"); err != nil {
		env.Logf("--silent-install devolveu erro (%v): %s", err, out)
	}
	installed := false
	for i := 0; i < 60; i++ {
		if fileExists(env.Paths.AppExe()) {
			installed = true
			break
		}
		env.Sleep(2 * time.Second)
	}
	if !installed {
		return nil, &UserError{"O PossoAtenderRemote não ficou instalado. Fale com o seu suporte e envie o arquivo helper.log."}
	}
	// Dá tempo ao serviço de arrancar e de gerar o ID
	env.Sleep(5 * time.Second)

	res := &InstallResult{}
	state := LoadState(env.Paths)

	if err := copyFile(p.HelperSource, env.Paths.HelperExe()); err != nil {
		env.Logf("auxiliar não copiado: %v", err)
	} else if out, err := env.Runner.Run(ctx, 30*time.Second, "schtasks", "/Create",
		"/TN", CheckTask, "/TR", `"`+env.Paths.HelperExe()+`" check`,
		"/SC", "HOURLY", "/MO", "1", "/RU", "SYSTEM", "/RL", "HIGHEST", "/F"); err != nil {
		env.Logf("tarefa de verificação não criada (%v): %s", err, out)
	}

	// Reinstalação por cima de um modo técnico já ativo: repõe o arquivo
	if state.Technician() && state.CustomClient != "" && p.Key == "" {
		if err := writeCustom(env, state.CustomClient); err != nil {
			env.Logf("custom.txt não reposto: %v", err)
		} else {
			RestartApp(ctx, env)
			env.Sleep(5 * time.Second)
		}
	}

	if id := ReadID(ctx, env, 10); id != "" {
		state.RustdeskID = id
		res.ID = id
		env.Logf("ID %s", id)
	} else {
		env.Logf("o programa não devolveu o ID")
		res.Message = "O programa foi instalado. Abra o PossoAtenderRemote para ver o ID deste computador."
	}

	if state.RustdeskID != "" {
		var err error
		for i := 0; i < 3; i++ {
			if err = Register(ctx, env, &state); err == nil {
				break
			}
			env.Sleep(3 * time.Second)
		}
		if err != nil {
			env.Logf("registo falhou: %v", err)
			res.Message = "Instalado, mas não foi possível avisar o servidor agora. O registo é refeito sozinho quando houver internet."
		} else {
			res.Registered = true
		}
	}
	state.LastRunAt = env.Now()
	if err := SaveState(env.Paths, state); err != nil {
		env.Logf("estado não gravado: %v", err)
	}

	if p.Key != "" {
		if err := Activate(ctx, env, &state, p.Key, 0); err != nil {
			env.Logf("ativação falhou: %v", err)
			res.Message = "Instalado em modo cliente. A chave de técnico não foi aceita: " + UserMessage(err)
		}
	}
	res.Technician = state.Technician()
	return res, nil
}

func copyFile(src, dst string) error {
	if src == dst {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
