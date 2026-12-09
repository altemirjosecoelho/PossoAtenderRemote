package par

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	calls   []string
	respond func(name string, args []string) (string, error)
}

func (f *fakeRunner) Run(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
	f.calls = append(f.calls, filepath.Base(name)+" "+strings.Join(args, " "))
	if f.respond != nil {
		return f.respond(name, args)
	}
	return "", nil
}

func (f *fakeRunner) ran(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

type fakeServer struct {
	registered  []RegisterRequest
	registerErr error
	moveTo      string
	activation  *Activation
	activateErr error
	activated   []ActivateRequest
	check       *CheckResult
	checkErr    error
	checks      int
}

func (f *fakeServer) Register(_ context.Context, in RegisterRequest) (*Registration, error) {
	f.registered = append(f.registered, in)
	if f.registerErr != nil {
		return nil, f.registerErr
	}
	return &Registration{InstallToken: "install-token", APIURL: f.moveTo}, nil
}

func (f *fakeServer) Activate(_ context.Context, in ActivateRequest) (*Activation, error) {
	f.activated = append(f.activated, in)
	return f.activation, f.activateErr
}

func (f *fakeServer) Check(_ context.Context, _ string) (*CheckResult, error) {
	f.checks++
	return f.check, f.checkErr
}

const guidOutput = "HKEY_LOCAL_MACHINE\\SOFTWARE\\Microsoft\\Cryptography\r\n    MachineGuid    REG_SZ    1b4e28ba-2fa1-11d2-883f-0016d3cca427\r\n"

type fixture struct {
	env    Env
	runner *fakeRunner
	server *fakeServer
	now    time.Time
	source string
}

// newFixture monta pastas temporárias. `installed` cria já o programa na
// pasta de instalação; senão, é o `--silent-install` falso que o cria.
func newFixture(t *testing.T, installed bool) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), source: filepath.Join(root, "src")}
	paths := Paths{
		InstallDir:    filepath.Join(root, "pf", AppName),
		StateDir:      filepath.Join(root, "pd", AppName),
		ServiceConfig: filepath.Join(root, "svc", AppName+".toml"),
	}
	must(t, os.MkdirAll(f.source, 0o755))
	must(t, os.WriteFile(filepath.Join(f.source, AppName+".exe"), []byte("exe"), 0o755))
	must(t, os.WriteFile(filepath.Join(f.source, HelperFile), []byte("helper"), 0o755))
	install := func() {
		must(t, os.MkdirAll(paths.InstallDir, 0o755))
		must(t, os.WriteFile(paths.AppExe(), []byte("exe"), 0o755))
	}
	if installed {
		install()
	}
	f.runner = &fakeRunner{respond: func(name string, args []string) (string, error) {
		switch {
		case len(args) > 0 && args[0] == "--silent-install":
			install()
		case len(args) > 0 && args[0] == "--get-id":
			return "123456789\n", nil
		case name == "reg":
			return guidOutput, nil
		}
		return "", nil
	}}
	f.server = &fakeServer{
		activation: &Activation{Token: "act-token", CustomClient: "SIGNED", CompanyName: "Acme", UserName: "Ana",
			CheckIntervalHours: 6, OfflineGraceHours: 72},
		check: &CheckResult{Status: "active", CheckIntervalHours: 6, OfflineGraceHours: 72},
	}
	f.env = Env{
		Runner: f.runner, Paths: paths, Server: f.server, Version: "test",
		Sleep: func(time.Duration) {},
		Now:   func() time.Time { return f.now },
		Logf:  func(string, ...any) {},
	}
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) install(t *testing.T, key string) *InstallResult {
	t.Helper()
	res, err := Install(context.Background(), f.env, InstallParams{
		SourceDir: f.source, HelperSource: filepath.Join(f.source, HelperFile), Key: key,
	})
	must(t, err)
	return res
}

func TestParseID(t *testing.T) {
	if got := ParseID("aviso qualquer\r\n 123 456 789 \r\n"); got != "123456789" {
		t.Fatalf("ParseID = %q", got)
	}
	if got := ParseConfigID("enc_id = 'abc'\nid = '987654321'\npassword = ''\n"); got != "987654321" {
		t.Fatalf("ParseConfigID = %q", got)
	}
	if got := ParseConfigID("enc_id = '00abc'\n"); got != "" {
		t.Fatalf("ParseConfigID sem id = %q", got)
	}
}

func TestInstallClientMode(t *testing.T) {
	f := newFixture(t, false)
	res := f.install(t, "")

	if res.ID != "123456789" || !res.Registered || res.Technician || res.Message != "" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if len(f.server.registered) != 1 || f.server.registered[0].RustdeskID != "123456789" {
		t.Fatalf("registo inesperado: %+v", f.server.registered)
	}
	if !fileExists(f.env.Paths.HelperExe()) {
		t.Fatal("auxiliar não copiado para a pasta de instalação")
	}
	if !f.runner.ran("schtasks /Create /TN " + CheckTask) {
		t.Fatalf("tarefa não criada: %v", f.runner.calls)
	}
	if fileExists(f.env.Paths.CustomTxt()) {
		t.Fatal("modo cliente não deve ter custom.txt")
	}
	if s := LoadState(f.env.Paths); s.InstallToken != "install-token" || s.Technician() {
		t.Fatalf("estado inesperado: %+v", s)
	}
}

func TestInstallFallsBackToServiceConfigForID(t *testing.T) {
	f := newFixture(t, false)
	inner := f.runner.respond
	f.runner.respond = func(name string, args []string) (string, error) {
		if len(args) > 0 && args[0] == "--get-id" {
			return "", errors.New("sem saída")
		}
		return inner(name, args)
	}
	must(t, os.MkdirAll(filepath.Dir(f.env.Paths.ServiceConfig), 0o755))
	must(t, os.WriteFile(f.env.Paths.ServiceConfig, []byte("id = '555666777'\n"), 0o644))

	if res := f.install(t, ""); res.ID != "555666777" || !res.Registered {
		t.Fatalf("resultado inesperado: %+v", res)
	}
}

func TestInstallFailsWhenProgramDoesNotAppear(t *testing.T) {
	f := newFixture(t, false)
	f.runner.respond = func(string, []string) (string, error) { return "", nil }
	_, err := Install(context.Background(), f.env, InstallParams{SourceDir: f.source})
	var ue *UserError
	if !errors.As(err, &ue) {
		t.Fatalf("esperava UserError, veio %v", err)
	}
}

func TestInstallWithKeyActivatesTechnician(t *testing.T) {
	f := newFixture(t, false)
	res := f.install(t, " ABCD-EFGH ")

	if !res.Technician || res.Message != "" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	raw, err := os.ReadFile(f.env.Paths.CustomTxt())
	if err != nil || string(raw) != "SIGNED" {
		t.Fatalf("custom.txt = %q (%v)", raw, err)
	}
	got := f.server.activated[0]
	if got.Key != "ABCD-EFGH" || got.RustdeskID != "123456789" || len(got.MachineID) != 64 {
		t.Fatalf("pedido de ativação inesperado: %+v", got)
	}
	if !f.runner.ran("sc start " + AppName) {
		t.Fatal("programa não reiniciado depois da ativação")
	}
}

func TestInstallWithRejectedKeyStaysClient(t *testing.T) {
	f := newFixture(t, false)
	f.server.activateErr = &UserError{"Chave inválida ou expirada"}
	res := f.install(t, "ZZZZ-ZZZZ")

	if res.Technician || !strings.Contains(res.Message, "Chave inválida ou expirada") {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if fileExists(f.env.Paths.CustomTxt()) {
		t.Fatal("chave recusada não pode deixar custom.txt")
	}
}

func activated(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t, false)
	f.install(t, "ABCD-EFGH")
	f.runner.calls = nil
	f.server.registered = nil
	return f
}

func TestCheckIsThrottled(t *testing.T) {
	f := activated(t)
	f.now = f.now.Add(time.Hour)
	Check(context.Background(), f.env, false)
	if f.server.checks != 0 {
		t.Fatal("check antes do intervalo não deve falar com o servidor")
	}
	f.now = f.now.Add(6 * time.Hour)
	Check(context.Background(), f.env, false)
	if f.server.checks != 1 || len(f.server.registered) != 1 {
		t.Fatalf("checks=%d registos=%d", f.server.checks, len(f.server.registered))
	}
}

func TestCheckRevokedGoesBackToClient(t *testing.T) {
	f := activated(t)
	f.server.check = &CheckResult{Status: "revoked"}
	Check(context.Background(), f.env, true)

	if fileExists(f.env.Paths.CustomTxt()) {
		t.Fatal("custom.txt devia ter sido removido")
	}
	if s := LoadState(f.env.Paths); s.Technician() || s.CustomClient != "" {
		t.Fatalf("estado ainda técnico: %+v", s)
	}
	if !f.runner.ran("sc start " + AppName) {
		t.Fatal("programa não reiniciado depois da revogação")
	}
}

func TestCheckOfflineKeepsTechnicianUntilGrace(t *testing.T) {
	f := activated(t)
	f.server.checkErr = ErrOffline
	f.server.registerErr = ErrOffline

	f.now = f.now.Add(71 * time.Hour)
	Check(context.Background(), f.env, true)
	if !LoadState(f.env.Paths).Technician() || !fileExists(f.env.Paths.CustomTxt()) {
		t.Fatal("dentro da tolerância o modo técnico continua")
	}

	f.now = f.now.Add(2 * time.Hour)
	Check(context.Background(), f.env, true)
	if LoadState(f.env.Paths).Technician() || fileExists(f.env.Paths.CustomTxt()) {
		t.Fatal("além da tolerância volta ao modo cliente")
	}
}

func TestCheckServerErrorDoesNotRevoke(t *testing.T) {
	f := activated(t)
	f.server.checkErr = errors.New("servidor respondeu HTTP 400")
	f.now = f.now.Add(100 * time.Hour)
	Check(context.Background(), f.env, true)
	if !LoadState(f.env.Paths).Technician() {
		t.Fatal("erro que não é 'revoked' nem falta de rede não revoga")
	}
}

func TestCheckRestoresCustomAfterReinstall(t *testing.T) {
	f := activated(t)
	must(t, os.Remove(f.env.Paths.CustomTxt()))
	Check(context.Background(), f.env, false)
	raw, _ := os.ReadFile(f.env.Paths.CustomTxt())
	if string(raw) != "SIGNED" {
		t.Fatalf("custom.txt não reposto: %q", raw)
	}
}

func TestReinstallKeepsTechnician(t *testing.T) {
	f := activated(t)
	must(t, os.Remove(f.env.Paths.CustomTxt()))
	res := f.install(t, "")
	if !res.Technician || !fileExists(f.env.Paths.CustomTxt()) {
		t.Fatalf("reinstalação perdeu o modo técnico: %+v", res)
	}
	if len(f.server.activated) != 1 {
		t.Fatal("reinstalação não deve gastar outra chave")
	}
}

func TestActivateFromProgramSparesCallerWindow(t *testing.T) {
	f := newFixture(t, true)
	state := State{RustdeskID: "123456789"}
	must(t, Activate(context.Background(), f.env, &state, "ABCD-EFGH", 4321))

	raw, err := os.ReadFile(f.env.Paths.CustomTxt())
	if err != nil || string(raw) != "SIGNED" {
		t.Fatalf("custom.txt = %q (%v)", raw, err)
	}
	want := "taskkill /F /FI IMAGENAME eq " + AppName + ".exe /FI PID ne 4321"
	if !f.runner.ran(want) {
		t.Fatalf("a janela que pediu a ativação não foi poupada: %v", f.runner.calls)
	}
	if f.runner.ran("taskkill /F /IM") {
		t.Fatal("fechou todos os processos, inclusive quem espera o resultado")
	}
	if !f.runner.ran("sc stop "+AppName) || !f.runner.ran("sc start "+AppName) {
		t.Fatal("serviço não reiniciado")
	}
}

func TestRegisterFollowsServerMove(t *testing.T) {
	f := newFixture(t, true)
	state := State{RustdeskID: "123456789"}

	f.server.moveTo = "http://inseguro.example"
	must(t, Register(context.Background(), f.env, &state))
	if state.ServerURL != "" {
		t.Fatalf("aceitou endereço sem https: %q", state.ServerURL)
	}

	f.server.moveTo = "https://novo.example/"
	must(t, Register(context.Background(), f.env, &state))
	if state.ServerURL != "https://novo.example" || state.InstallToken != "install-token" {
		t.Fatalf("estado inesperado: %+v", state)
	}
}

func TestClientFallsBackToBuildAddress(t *testing.T) {
	build := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"installToken":"tok"}`))
	}))
	defer build.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close() // endereço que não responde

	c := NewClient(dead.URL)
	if _, err := c.Register(context.Background(), RegisterRequest{RustdeskID: "1"}); !errors.Is(err, ErrOffline) {
		t.Fatalf("sem fallback devia ficar offline, veio %v", err)
	}
	c.Fallback = build.URL
	res, err := c.Register(context.Background(), RegisterRequest{RustdeskID: "1"})
	if err != nil || res.InstallToken != "tok" {
		t.Fatalf("fallback não usado: %+v %v", res, err)
	}
}
