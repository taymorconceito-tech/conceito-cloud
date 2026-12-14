#!/usr/bin/env bash
# Liga, troca de lugar ou desliga o backup da nuvem. O backup é opcional, e vai para outro disco deste
# computador ou para outro servidor, por SSH:
#   bash scripts/configurar-backup.sh
# Trocar ou desligar não apaga as cópias que já existem.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/comum.sh

[ -f .env ] || falhar 'a nuvem ainda não foi instalada. Rode antes: bash scripts/instalar-servidor.sh'
SUDO=
docker info > /dev/null 2>&1 || SUDO=sudo
compose() { $SUDO docker compose "$@"; }
# Com os valores novos, antes de gravá-los: uma tentativa que falhe não estraga o backup que já funciona.
backup() { $SUDO env "BACKUP_DIR=$pasta" "BACKUP_SERVIDOR=$servidor" docker compose run --rm --no-deps -T backup "$@"; }

perfis="$(ler_env COMPOSE_PROFILES)"
pasta="$(ler_env BACKUP_DIR)"
servidor="$(ler_env BACKUP_SERVIDOR)"
resposta=

em_disco() {
  local dados
  dados="$(ler_env DATA_DIR)"
  servidor=
  echo
  echo 'O disco precisa já estar montado (docs/guia-de-instalacao.md, "Discos").'
  while :; do
    perguntar pasta 'Pasta do disco de backup, como /mnt/backup (só Enter: desistir)' ''
    [ -n "$pasta" ] || exit 0
    [[ "$pasta" =~ ^/[A-Za-z0-9._/-]+$ ]] || { echo 'Use um caminho completo, sem espaços nem acentos.'; continue; }
    mountpoint -q "$pasta" || { echo "Não há disco montado em $pasta."; continue; }
    [ "$(stat -c %d "$pasta")" != "$($SUDO stat -c %d "$dados")" ] || { echo 'Esse é o mesmo disco dos arquivos: se ele quebrar, perde-se tudo. Use outro.'; continue; }
    break
  done
  echo 'Preparando...'
  compose build --quiet backup
}

em_servidor() {
  local usuario maquina porta destino publica identidade
  echo
  echo 'O outro computador precisa aceitar SSH e estar ligado na hora do backup.'
  while :; do
    perguntar maquina 'Endereço do outro servidor, como 192.168.1.30 (só Enter: desistir)' ''
    [ -n "$maquina" ] || exit 0
    [[ "$maquina" =~ ^[A-Za-z0-9][A-Za-z0-9.-]*$ ]] || { echo 'Use só o IP ou o nome, sem usuário nem porta.'; continue; }
    if [[ "$maquina" =~ ^(localhost|127\..*)$ ]] || [[ " $(hostname -I) " == *" $maquina "* ]]; then
      echo 'Esse é este mesmo computador. Use outro.'
      continue
    fi
    break
  done
  while :; do
    perguntar porta 'Porta do SSH' 22
    [[ ! "$porta" =~ ^[0-9]{1,5}$ ]] || break
    echo 'A porta é um número.'
  done
  while :; do
    perguntar usuario 'Usuário nesse servidor' ''
    [[ ! "$usuario" =~ ^[A-Za-z_][A-Za-z0-9._-]*$ ]] || break
    echo 'Use o nome com que você entra nele por SSH.'
  done
  while :; do
    perguntar destino 'Pasta para o backup (sem / no começo, fica na pasta do usuário)' conceito-backup
    [[ ! "$destino" =~ ^[A-Za-z0-9._/-]+$ ]] || break
    echo 'Use um caminho sem espaços nem acentos.'
  done
  servidor="sftp://$usuario@$maquina:$porta/$destino"
  # O compose exige que a pasta do disco exista, mesmo sem usá-la.
  pasta=./deploy/backup

  echo 'Preparando...'
  compose build --quiet backup
  identidade="$(backup identidade)" || falhar "nenhum SSH respondeu em $maquina, porta $porta. Nada foi mudado"
  echo
  echo "O servidor em $maquina se apresentou assim:"
  echo "$identidade"
  echo 'Para conferir, rode nele:  for f in /etc/ssh/ssh_host_*.pub; do ssh-keygen -lf "$f"; done'
  perguntar resposta 'É ele mesmo? (s/n)' ''
  [[ "$resposta" == [sS]* ]] || falhar 'nada foi mudado'
  backup confiar

  publica="$(backup chave)"
  echo
  echo "Agora entre em $maquina com o usuário $usuario e rode esta linha. Ela só deixa o backup gravar"
  echo 'arquivos, sem dar terminal:'
  echo
  echo "mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo 'restrict,command=\"internal-sftp\" $publica' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys"
  echo
  perguntar resposta 'Depois de rodar, aperte Enter aqui' ''
}

ligar() {
  while ! backup iniciar; do
    perguntar resposta 'Não deu certo (o motivo está acima). Enter tenta de novo; n desiste' ''
    [[ "$resposta" != [nN]* ]] || falhar 'nada foi mudado'
  done
  gravar_env BACKUP_DIR "$pasta"
  gravar_env BACKUP_SERVIDOR "$servidor"
  [[ ",$perfis," == *,backup,* ]] || perfis="${perfis:+$perfis,}backup"
  gravar_env COMPOSE_PROFILES "$perfis"
  compose up -d
  cat << FIM

Backup ligado. A primeira cópia começa agora e pode levar horas; depois, é todo dia às $(ler_env BACKUP_HORA).
  Ver como está:  docker compose exec backup backup estado

Anote a senha do backup no gerenciador de senhas, FORA deste computador. Sem ela, ele não abre:
  grep BACKUP_SENHA $PWD/.env
FIM
}

desligar() {
  [[ ",$perfis," == *,backup,* ]] || { echo 'O backup continua desligado.'; return 0; }
  perguntar resposta 'Sem backup, um disco quebrado leva todos os arquivos. Desligar mesmo? (s/n)' ''
  [[ "$resposta" == [sS]* ]] || { echo 'Nada foi mudado.'; return 0; }
  compose --profile backup stop backup
  compose --profile backup rm -f backup
  perfis=",$perfis,"
  perfis="${perfis//,backup,/,}" perfis="${perfis#,}"
  gravar_env COMPOSE_PROFILES "${perfis%,}"
  compose up -d
  echo 'Backup desligado. As cópias que já existem continuam onde estão.'
}

titulo 'Backup'
if [[ ",$perfis," != *,backup,* ]]; then
  echo 'Hoje: desligado. Se o disco da nuvem quebrar, os arquivos se perdem.'
elif [ -n "$servidor" ]; then
  echo "Hoje: em outro servidor, $servidor"
else
  echo "Hoje: no disco em $pasta"
fi
cat << 'FIM'

  1) Em outro disco deste computador
  2) Em outro servidor, por SSH
  3) Não usar backup

FIM
perguntar opcao 'Escolha (só Enter: deixar como está)' ''
case "$opcao" in
  '') echo 'Nada foi mudado.' ;;
  1) em_disco; ligar ;;
  2) em_servidor; ligar ;;
  3) desligar ;;
  *) falhar 'escolha 1, 2 ou 3' ;;
esac
