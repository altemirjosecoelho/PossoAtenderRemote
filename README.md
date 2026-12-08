# PossoAtenderRemote

Cliente de acesso remoto do [PossoAtender](https://possoatender.com), baseado no
[RustDesk](https://github.com/rustdesk/rustdesk).

> **Estado:** em planejamento. Ainda não há binários nem patches publicados.

## O que é

Um único instalador para Windows:

- **Modo cliente** (padrão): o computador só recebe conexões. Mostra um ID, e cada acesso
  precisa ser autorizado com um clique por quem está na máquina.
- **Modo técnico**: liberado com uma chave gerada no painel do PossoAtender, permite
  conectar a outras máquinas.

## Como este repositório é organizado

Não é um fork permanente. O programa é compilado a partir de uma versão fixa do RustDesk,
com um conjunto pequeno de alterações aplicado por cima:

| Caminho | Conteúdo |
|---|---|
| `UPSTREAM` | Versão do RustDesk usada como base |
| `patches/` | Alterações aplicadas sobre o código do RustDesk |
| `branding/` | Ícones e imagens |
| `helper/` | Programa auxiliar de instalação e ativação (Go) |
| `installer/` | Script do instalador (Inno Setup) |
| `keys/` | Chaves **públicas** usadas pelo programa |

Cada release trará, além do instalador, o código-fonte completo já com as alterações aplicadas.

## Licença

[AGPL-3.0](LICENSE), a mesma do RustDesk. Este projeto é uma obra derivada do RustDesk,
© dos seus autores e colaboradores. "RustDesk" é marca dos seus titulares; este projeto não é
afiliado nem endossado por eles.
