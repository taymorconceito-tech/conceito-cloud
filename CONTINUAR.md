# Continuar a construção no GitHub Codespaces

## Para você

1. Abra o Codespace deste repositório no VS Code (`Ctrl+Shift+P` → **Codespaces: Connect to Codespace** ou **Create New Codespace**, máquina de 2 cores).
2. No terminal do Codespace (`Ctrl+'`), rode:
   ```bash
   bash scripts/continuar-no-codespace.sh
   ```
   Ele confere Node, Go, Docker e Claude Code, configura as permissões do projeto e mostra onde paramos.
3. Rode `claude`, faça login e cole a mensagem abaixo.
4. Ao terminar o dia: `Ctrl+Shift+P` → **Codespaces: Stop Current Codespace** (para não gastar as ~60 h grátis do mês).

## Mensagem para o Claude

Copie e cole tudo entre as linhas:

---

Você está continuando o projeto Conceito Cloud, que começou em outra máquina. Fale comigo em português.

1. Leia, nesta ordem: `docs/claude-stack/progresso.md`, `docs/claude-stack/ideia-2026-12-11-conceito-cloud.md`, `docs/claude-stack/arquitetura.md`, os ADRs em `docs/claude-stack/adr/` e `docs/claude-stack/plano-2026-12-11-conceito-cloud.md`.
2. Siga o método da skill `/criar` (em `.claude/skills/criar/SKILL.md`). A Fase 1 está concluída: **aprovo o plano, a instalação das dependências listadas nele e a configuração de permissões deste projeto**. Comece a Fase 2 pela etapa 4 (Implementação), no marco M0, passo 1, e siga os passos do plano em ordem, sem parar entre as etapas.
3. Ajustes ao `/criar` neste ambiente:
   - Não rode `~/.claude/claude-stack/bin/modo-auto` nem `bin/dev-auto`: eles não existem aqui. As permissões já foram configuradas por `scripts/continuar-no-codespace.sh`.
   - Antes de instalar cada dependência, confira a versão atual com `npm view <pacote> version` ou `go list -m -versions <módulo>` e anote mudanças de versão principal em `progresso.md`.
   - Use as skills do projeto (`/testar`, `/seguranca`, `/revisar`, `/entregar`, `/investigar`) nas etapas 5 a 8.
4. Regras que valem sempre:
   - Commits locais, pequenos, no imperativo e **sem assinatura de IA** (nada de `Co-Authored-By` ou "Generated with").
   - **Não faça `git push`** sem eu pedir nesta conversa.
   - Não instale pacote fora do plano sem perguntar.
   - Nunca coloque segredos no Git (`.env` fica de fora; o `.env.example` vai sem valores reais).
   - Atualize `docs/claude-stack/progresso.md` ao fim de cada passo. Se a ferramenta de artifacts do claude.ai estiver disponível, mova também os cartões do kanban (endereço e formato em `progresso.md`); se não estiver, anote em `progresso.md` quais cartões mudaram, para eu atualizar depois.
5. O login com Google usa Firebase, mas nos testes ele é simulado. Só me peça as credenciais do Firebase quando chegar a hora do teste real.
6. Só pare quando algo depender de mim. Nesse caso, diga a etapa, o motivo e exatamente o que preciso fazer.

---
