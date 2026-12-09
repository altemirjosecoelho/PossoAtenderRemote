// Package par implementa o auxiliar do PossoAtenderRemote: instala o
// programa, regista o ID no servidor do PossoAtender, ativa o modo técnico
// com uma chave e confere periodicamente se a ativação ainda vale.
package par

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// UserError é um erro cuja mensagem pode ser mostrada a quem instala.
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

// UserMessage devolve o texto a mostrar no instalador para qualquer erro.
func UserMessage(err error) string {
	var ue *UserError
	if errors.As(err, &ue) {
		return ue.Msg
	}
	return "Detalhe técnico: " + err.Error()
}

// ErrOffline: o servidor não respondeu (sem rede, DNS, tempo esgotado).
var ErrOffline = &UserError{"Sem ligação ao servidor do PossoAtender. Verifique a internet e tente de novo."}

// Server é a parte do backend que o auxiliar usa (trocável nos testes).
type Server interface {
	Register(ctx context.Context, in RegisterRequest) (*Registration, error)
	Activate(ctx context.Context, in ActivateRequest) (*Activation, error)
	Check(ctx context.Context, token string) (*CheckResult, error)
}

// RegisterRequest espelha RegisterRemoteInstallationDto.
type RegisterRequest struct {
	RustdeskID   string `json:"rustdeskId"`
	Hostname     string `json:"hostname,omitempty"`
	OSInfo       string `json:"osInfo,omitempty"`
	AppVersion   string `json:"appVersion,omitempty"`
	InstallToken string `json:"installToken,omitempty"`
}

// Registration é a resposta do registo. APIURL, quando vem, é o endereço
// que o servidor manda esta instalação passar a usar (ver State.ServerURL).
type Registration struct {
	InstallToken string `json:"installToken"`
	APIURL       string `json:"apiUrl,omitempty"`
}

// ActivateRequest espelha ActivateRemoteTechnicianDto.
type ActivateRequest struct {
	Key        string `json:"key"`
	MachineID  string `json:"machineId"`
	RustdeskID string `json:"rustdeskId,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
}

// Activation espelha ActivateRemoteTechnicianResponseDto.
type Activation struct {
	Token              string `json:"token"`
	CustomClient       string `json:"customClient"`
	CompanyName        string `json:"companyName"`
	UserName           string `json:"userName"`
	CheckIntervalHours int    `json:"checkIntervalHours"`
	OfflineGraceHours  int    `json:"offlineGraceHours"`
}

// CheckResult espelha CheckRemoteTechnicianResponseDto.
type CheckResult struct {
	Status             string `json:"status"`
	CheckIntervalHours int    `json:"checkIntervalHours"`
	OfflineGraceHours  int    `json:"offlineGraceHours"`
}

// Client fala com os endpoints públicos /remote-access do backend.
type Client struct {
	BaseURL string
	// Fallback é o endereço do build, tentado quando BaseURL (um endereço
	// que o servidor mandou usar) não responde.
	Fallback string
	HTTP     *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	err := c.postTo(ctx, c.BaseURL, path, body, out)
	if errors.Is(err, ErrOffline) && c.Fallback != "" && c.Fallback != c.BaseURL {
		return c.postTo(ctx, c.Fallback, path, body, out)
	}
	return err
}

func (c *Client) postTo(ctx context.Context, base, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return ErrOffline
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("resposta inesperada do servidor: %w", err)
		}
		return nil
	case res.StatusCode == http.StatusTooManyRequests:
		return &UserError{"Muitas tentativas seguidas. Aguarde um minuto e tente de novo."}
	case res.StatusCode >= 500:
		// Servidor em manutenção conta como "sem resposta": não revoga nada
		return ErrOffline
	default:
		// O backend devolve { message } legível (chave inválida, plano sem o recurso)
		var e struct {
			Message any `json:"message"`
		}
		if json.Unmarshal(raw, &e) == nil {
			if s, ok := e.Message.(string); ok && s != "" {
				return &UserError{s}
			}
		}
		return fmt.Errorf("servidor respondeu HTTP %d", res.StatusCode)
	}
}

// Register regista (ou atualiza) esta instalação e devolve o seu token.
func (c *Client) Register(ctx context.Context, in RegisterRequest) (*Registration, error) {
	var out Registration
	if err := c.post(ctx, "/remote-access/installations", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// NormalizeServerURL aceita só https com host, sem credenciais, e devolve o
// endereço sem barra final; "" quando não serve.
func NormalizeServerURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}

// Activate troca a chave gerada no painel pelo modo técnico.
func (c *Client) Activate(ctx context.Context, in ActivateRequest) (*Activation, error) {
	var out Activation
	if err := c.post(ctx, "/remote-access/technician/activate", in, &out); err != nil {
		return nil, err
	}
	if out.Token == "" || out.CustomClient == "" {
		return nil, errors.New("resposta do servidor sem os dados da ativação")
	}
	return &out, nil
}

// Check pergunta se a ativação ainda vale.
func (c *Client) Check(ctx context.Context, token string) (*CheckResult, error) {
	var out CheckResult
	if err := c.post(ctx, "/remote-access/technician/check", map[string]string{"token": token}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
