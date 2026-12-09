package par

import (
	"context"
	"time"
)

// Runner executa um programa e devolve a saída — interface para os testes
// correrem em Linux sem tocar no sistema.
type Runner interface {
	Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error)
}
