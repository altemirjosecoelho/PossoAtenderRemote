package par

import (
	"context"
	"errors"
)

// Check é a verificação periódica (tarefa agendada, de hora em hora). Fala
// com o servidor no máximo uma vez por intervalo (6 h por omissão), a menos
// que `force`. Em modo técnico, devolve o programa ao modo cliente quando a
// ativação foi revogada ou o servidor está inalcançável há mais do que a
// tolerância (72 h por omissão).
func Check(ctx context.Context, env Env, force bool) {
	state := LoadState(env.Paths)
	now := env.Now()

	// Uma reinstalação apaga a pasta do programa: repõe o custom.txt guardado
	if state.Technician() && state.CustomClient != "" && fileExists(env.Paths.AppExe()) &&
		!fileExists(env.Paths.CustomTxt()) {
		if err := writeCustom(env, state.CustomClient); err == nil {
			env.Logf("custom.txt reposto")
			RestartApp(ctx, env)
		}
	}

	if !force && !state.LastRunAt.IsZero() && now.Sub(state.LastRunAt) < state.checkInterval() {
		return
	}
	state.LastRunAt = now

	if id := ReadID(ctx, env, 1); id != "" {
		state.RustdeskID = id
	}
	if state.RustdeskID != "" {
		if err := Register(ctx, env, &state); err != nil {
			env.Logf("registo: %v", err)
		}
	}

	if state.Technician() {
		res, err := env.Server.Check(ctx, state.ActivationToken)
		switch {
		case err == nil && res.Status == "active":
			state.LastOKAt = now
			state.CheckIntervalHours = res.CheckIntervalHours
			state.OfflineGraceHours = res.OfflineGraceHours
		case err == nil:
			Deactivate(ctx, env, &state, "revogado pelo servidor")
		case errors.Is(err, ErrOffline):
			if now.Sub(state.LastOKAt) > state.offlineGrace() {
				Deactivate(ctx, env, &state, "sem contato com o servidor além da tolerância")
			} else {
				env.Logf("servidor inalcançável; modo técnico mantido")
			}
		default:
			env.Logf("check: %v", err)
		}
	}

	if err := SaveState(env.Paths, state); err != nil {
		env.Logf("estado não gravado: %v", err)
	}
}
