#!/bin/sh
# Liga o Tailscale Funnel (porta 8443) só enquanto houver link temporário ativo (ADR 0009).
# Na dúvida, desliga: se a API parar de responder ou este serviço for encerrado, nada fica público.
set -u

API_URL="${API_URL:-http://api:3000}"
ALVO="${ALVO:-http://web:8443}"
INTERVALO="${INTERVALO:-60}"
MAX_FALHAS="${MAX_FALHAS:-3}"
PORTA=8443

log() { echo "funil: $*"; }

# 0 = ligado, 1 = desligado, 2 = o tailscaled não respondeu
estado() {
  json=$(timeout 30 tailscale funnel status --json) || return 2
  printf '%s' "$json" | tr -d ' \t\r\n' | grep -q ":$PORTA\":true"
}

ligar() {
  estado
  case $? in
    0) return 0 ;;
    2) log 'tailscaled não respondeu'; return 1 ;;
  esac
  # Sem o limite de tempo, o comando espera para sempre se o Funnel não estiver liberado na conta.
  timeout 30 tailscale funnel --bg --yes "--https=$PORTA" "$ALVO" </dev/null
  if estado; then log 'ligado: há link ativo'; else log 'ERRO: não consegui ligar'; return 1; fi
}

desligar() {
  estado
  case $? in
    1) return 0 ;;
    2) log 'tailscaled não respondeu'; return 1 ;;
  esac
  timeout 30 tailscale funnel "--https=$PORTA" off </dev/null
  estado
  if [ $? -eq 1 ]; then log "desligado: $1"; else log 'ERRO: não consegui desligar'; return 1; fi
}

encerrar() {
  desligar 'serviço encerrado'
  exit 0
}
trap encerrar TERM INT

falhas=0
while :; do
  resposta=$(wget -q -T 10 -O - "$API_URL/internal/links/ativos" 2>/dev/null)
  case "$resposta" in
    '{"ativos":true}') falhas=0; ligar ;;
    '{"ativos":false}') falhas=0; desligar 'nenhum link ativo' ;;
    *)
      falhas=$((falhas + 1))
      log "a API não respondeu ($falhas)"
      if [ "$falhas" -ge "$MAX_FALHAS" ]; then desligar 'API sem resposta'; fi
      ;;
  esac
  # Em segundo plano para o sinal de parada ser atendido na hora.
  sleep "$INTERVALO" &
  wait $!
done
