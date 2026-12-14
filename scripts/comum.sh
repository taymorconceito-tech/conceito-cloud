# Funções dos scripts que perguntam e mexem no .env. É lido com ". scripts/comum.sh", e não executado.

# As perguntas leem daqui. Os programas chamados não: um deles poderia engolir as respostas.
exec 3<&0 < /dev/null

titulo() { printf '\n== %s\n' "$*"; }
avisar() { printf 'ATENÇÃO: %s\n' "$*"; }
falhar() {
  printf '\nErro: %s\n' "$*" >&2
  exit 1
}
perguntar() { # variável, texto, padrão
  local _lida=
  printf '%s%s: ' "$2" "${3:+ [$3]}"
  read -r _lida <&3 || falhar 'faltou uma resposta, e parei aqui. Rode de novo para continuar'
  printf -v "$1" '%s' "${_lida:-${3:-}}"
}
ler_env() { sed -n "s/^$1=//p" .env | tail -1; }
gravar_env() { # troca a linha, mesmo com # na frente, ou acrescenta
  local novo
  novo="$(mktemp .env.XXXXXX)"
  CHAVE="$1" VALOR="$2" awk '
    BEGIN { c = ENVIRON["CHAVE"]; v = ENVIRON["VALOR"] }
    $0 ~ "^#?" c "=" { if (!feito) print c "=" v; feito = 1; next }
    { print }
    END { if (!feito) print c "=" v }' .env > "$novo"
  chmod 600 "$novo"
  mv "$novo" .env
}
