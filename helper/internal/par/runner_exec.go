package par

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ExecRunner corre processos reais, sem janela (ver hideWindow por SO).
type ExecRunner struct{}

// waitDelay é quanto se espera, depois de o processo sair ou ser morto pelo
// timeout, antes de desistir dos descritores que ele deixou abertos.
const waitDelay = 5 * time.Second

// Run devolve a saída do processo. A saída vai para um arquivo temporário e
// não para um pipe: a instalação silenciosa lança processos que continuam a
// correr e herdam o stdout — com pipe, o cmd.Wait só voltaria quando eles
// fechassem, e nem o timeout o destravava.
func (ExecRunner) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	cmd.WaitDelay = waitDelay

	outFile, tmpErr := os.CreateTemp("", "par-helper-*.out")
	if tmpErr == nil {
		defer os.Remove(outFile.Name())
		defer outFile.Close()
		cmd.Stdout = outFile
		cmd.Stderr = outFile
	}

	err := cmd.Run()

	text := ""
	if tmpErr == nil {
		if raw, readErr := os.ReadFile(outFile.Name()); readErr == nil {
			text = strings.TrimSpace(string(raw))
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("%s excedeu %s", name, timeout)
	}
	return text, err
}
