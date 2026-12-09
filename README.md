# PossoAtenderRemote

Cliente de acesso remoto do [PossoAtender](https://possoatender.com), baseado no
[RustDesk](https://github.com/rustdesk/rustdesk).

> **Estado:** em desenvolvimento. O pipeline já gera o programa e o instalador para Windows,
> ainda **sem assinatura de código** e sem release publicado.

## O que é

Um único instalador para Windows:

- **Modo cliente** (padrão): o computador só recebe conexões. Mostra um ID, e cada acesso
  precisa ser autorizado com um clique por quem está na máquina.
- **Modo técnico**: liberado com uma chave gerada no painel do PossoAtender, permite
  conectar a outras máquinas. A chave é digitada dentro do programa (menu ⋮ ao lado do
  ID → Configurações → Geral → Modo técnico); o Windows pede permissão de administrador
  e o programa reinicia já no modo técnico. O instalador não pede chave.

## Como este repositório é organizado

Não é um fork permanente. O programa é compilado a partir de uma versão fixa do RustDesk,
com um conjunto pequeno de alterações aplicado por cima:

| Caminho | Conteúdo |
|---|---|
| `UPSTREAM` | Versão do RustDesk usada como base |
| `patches/` | Alterações aplicadas sobre o código do RustDesk |
| `branding/` | Ícone de origem (SVG) |
| `helper/` | Programa auxiliar de instalação e ativação (Go) |
| `installer/` | Script do instalador (Inno Setup) |
| `keys/` | Chaves **públicas** usadas pelo programa |
| `VERSION` | Versão do instalador e do auxiliar |
| `scripts/` | Aplicar os patches, gerar os ícones e aplicar a marca |
| `.github/workflows/build-windows.yml` | Compila o programa para Windows x64 |

## Como compilar

O workflow **Build Windows** baixa o RustDesk na versão de `UPSTREAM`, aplica os patches e
compila. Para reproduzir a árvore de código localmente:

```bash
git clone --recurse-submodules --branch "$(sed -n 's/^rustdesk=//p' UPSTREAM)" \
  https://github.com/rustdesk/rustdesk.git upstream
scripts/apply-patches.sh upstream
```

Cada execução do workflow publica também o código-fonte já com os patches aplicados.

Cada release trará, além do instalador, o código-fonte completo já com as alterações aplicadas.

## Licença

[AGPL-3.0](LICENSE), a mesma do RustDesk. Este projeto é uma obra derivada do RustDesk,
© dos seus autores e colaboradores. "RustDesk" é marca dos seus titulares; este projeto não é
afiliado nem endossado por eles.
