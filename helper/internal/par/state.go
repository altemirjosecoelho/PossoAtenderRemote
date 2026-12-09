package par

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	// AppName é o nome do programa: pasta de instalação, executável e serviço.
	AppName    = "PossoAtenderRemote"
	HelperFile = "PossoAtenderRemoteHelper.exe"
	// CheckTask é apagada pela desinstalação do programa (patch 0003).
	CheckTask = AppName + " Check"

	stateFile  = "helper.json"
	customFile = "custom.txt"

	defaultCheckIntervalHours = 6
	defaultOfflineGraceHours  = 72
)

// Paths são os lugares que o auxiliar toca; os testes apontam para pastas temporárias.
type Paths struct {
	InstallDir string // %ProgramFiles%\PossoAtenderRemote
	StateDir   string // %ProgramData%\PossoAtenderRemote
	// ServiceConfig é o arquivo de configuração do serviço, de onde se lê o
	// ID quando `--get-id` não responde.
	ServiceConfig string
}

func (p Paths) AppExe() string    { return filepath.Join(p.InstallDir, AppName+".exe") }
func (p Paths) HelperExe() string { return filepath.Join(p.InstallDir, HelperFile) }
func (p Paths) CustomTxt() string { return filepath.Join(p.InstallDir, customFile) }
func (p Paths) StateFile() string { return filepath.Join(p.StateDir, stateFile) }
func (p Paths) LogFile() string   { return filepath.Join(p.StateDir, "helper.log") }

// DefaultPaths resolve as pastas a partir do ambiente do Windows.
func DefaultPaths() Paths {
	pf := firstEnv("ProgramW6432", "ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	pd := firstEnv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	windir := firstEnv("SystemRoot", "windir")
	if windir == "" {
		windir = `C:\Windows`
	}
	return Paths{
		InstallDir: filepath.Join(pf, AppName),
		StateDir:   filepath.Join(pd, AppName),
		ServiceConfig: filepath.Join(windir, "ServiceProfiles", "LocalService", "AppData", "Roaming",
			AppName, "config", AppName+".toml"),
	}
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

// State é o que o auxiliar lembra entre execuções.
type State struct {
	RustdeskID   string `json:"rustdeskId,omitempty"`
	InstallToken string `json:"installToken,omitempty"`
	// ServerURL: endereço que o servidor mandou usar no lugar do do build
	// (resposta do registo). Vazio = endereço do build. Existe para o
	// produto poder mudar de endereço sem reinstalar as máquinas.
	ServerURL string `json:"serverUrl,omitempty"`

	// Modo técnico: vazio = modo cliente.
	ActivationToken string `json:"activationToken,omitempty"`
	// CustomClient é o custom.txt assinado; guardado para o repor depois de
	// uma reinstalação (que apaga a pasta do programa).
	CustomClient       string    `json:"customClient,omitempty"`
	CompanyName        string    `json:"companyName,omitempty"`
	UserName           string    `json:"userName,omitempty"`
	CheckIntervalHours int       `json:"checkIntervalHours,omitempty"`
	OfflineGraceHours  int       `json:"offlineGraceHours,omitempty"`
	LastOKAt           time.Time `json:"lastOkAt,omitempty"`
	// LastRunAt: última vez que o `check` falou com o servidor (com ou sem sucesso).
	LastRunAt time.Time `json:"lastRunAt,omitempty"`
}

func (s State) Technician() bool { return s.ActivationToken != "" }

func (s State) checkInterval() time.Duration {
	h := s.CheckIntervalHours
	if h <= 0 {
		h = defaultCheckIntervalHours
	}
	return time.Duration(h) * time.Hour
}

func (s State) offlineGrace() time.Duration {
	h := s.OfflineGraceHours
	if h <= 0 {
		h = defaultOfflineGraceHours
	}
	return time.Duration(h) * time.Hour
}

func (s *State) clearActivation() {
	s.ActivationToken = ""
	s.CustomClient = ""
	s.CompanyName = ""
	s.UserName = ""
	s.LastOKAt = time.Time{}
}

// LoadState devolve o estado gravado; arquivo ausente ou ilegível = estado vazio.
func LoadState(p Paths) State {
	var s State
	raw, err := os.ReadFile(p.StateFile())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(raw, &s)
	return s
}

func SaveState(p Paths, s State) error {
	if err := os.MkdirAll(p.StateDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.StateFile() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.StateFile())
}
