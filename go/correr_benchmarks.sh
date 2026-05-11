#!/usr/bin/env bash
# ============================================================
# correr_benchmarks.sh
#
# Corre el benchmark del SECUENCIAL (100 corridas) y al terminar
# arranca el del CONCURRENTE (100 corridas). Ambos con -resume,
# así que si WSL crashea solo tenés que volver a correr este
# script y continúa desde donde quedó.
#
# Tiempo estimado total: ~2h 42min
#   - compilación: ~5 seg
#   - secuencial:  ~2h 18min
#   - concurrente: ~24 min
#
# RECOMENDADO: correr dentro de tmux para sobrevivir si VSCode
# o la sesión WSL se cae:
#   tmux new -s bench
#   ./correr_benchmarks.sh
# Para reattachear después: tmux attach -t bench
# ============================================================

set -u  # error si variable no definida (NO usamos -e: queremos seguir si falla uno)

cd "$(dirname "$0")"  # posicionarse en go/

GO="/usr/local/go/bin/go"
if [ ! -x "$GO" ]; then
    GO="go"  # fallback al PATH
fi

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

t0_total=$(date +%s)

log "============================================================"
log "  BENCHMARK COMPLETO — secuencial + concurrente (100 c/u)"
log "============================================================"
log "Workdir: $(pwd)"
log "Go:      $($GO version 2>&1 || echo '(no disponible)')"
log ""

# ────────────────────────────────────────────────────────────
# Paso 1: compilar binarios
# ────────────────────────────────────────────────────────────
log "Paso 1/3 — compilando binarios..."
if ! "$GO" build -o bin/secuencial ./secuencial/ 2>&1; then
    log "✗ ERROR compilando secuencial. Abortando."
    exit 1
fi
if ! "$GO" build -o bin/concurrente ./concurrente/ 2>&1; then
    log "✗ ERROR compilando concurrente. Abortando."
    exit 1
fi
log "✓ binarios listos: bin/secuencial, bin/concurrente"
log ""

# Asegurar que existe la carpeta benchmark/
mkdir -p benchmark

# ────────────────────────────────────────────────────────────
# Paso 2: SECUENCIAL (~2h 18min)
# ────────────────────────────────────────────────────────────
log "============================================================"
log "  Paso 2/3 — SECUENCIAL: 100 corridas (~2h 18min)"
log "============================================================"
t0_seq=$(date +%s)
"$GO" run ./benchmark/secuencial/ -n=100 -resume 2>&1 | tee -a benchmark/secuencial.log
status_seq=${PIPESTATUS[0]}
t1_seq=$(date +%s)
dur_seq=$((t1_seq - t0_seq))
log ""
log "Secuencial: exit=$status_seq  duración=$((dur_seq/60))min $((dur_seq%60))seg"
log ""

# ────────────────────────────────────────────────────────────
# Paso 3: CONCURRENTE (~24 min)
# ────────────────────────────────────────────────────────────
log "============================================================"
log "  Paso 3/3 — CONCURRENTE: 100 corridas (~24 min)"
log "============================================================"
t0_conc=$(date +%s)
"$GO" run ./benchmark/concurrente/ -n=100 -resume 2>&1 | tee -a benchmark/concurrente.log
status_conc=${PIPESTATUS[0]}
t1_conc=$(date +%s)
dur_conc=$((t1_conc - t0_conc))
log ""
log "Concurrente: exit=$status_conc  duración=$((dur_conc/60))min $((dur_conc%60))seg"
log ""

# ────────────────────────────────────────────────────────────
# Resumen final
# ────────────────────────────────────────────────────────────
t_total_end=$(date +%s)
dur_total=$((t_total_end - t0_total))

log "============================================================"
log "  RESUMEN FINAL"
log "============================================================"
log "Secuencial : exit=$status_seq, duración=$((dur_seq/60))min"
log "Concurrente: exit=$status_conc, duración=$((dur_conc/60))min"
log "TOTAL      : $((dur_total/60))min $((dur_total%60))seg"
log ""
log "Archivos generados:"
log "  benchmark/secuencial_crudo.csv      (100 corridas detalladas)"
log "  benchmark/secuencial_resumen.csv    (estadísticas agregadas)"
log "  benchmark/concurrente_crudo.csv     (100 corridas detalladas)"
log "  benchmark/concurrente_resumen.csv   (estadísticas agregadas)"
log ""
log "Logs completos:"
log "  benchmark/secuencial.log"
log "  benchmark/concurrente.log"
log ""

if [ "$status_seq" -eq 0 ] && [ "$status_conc" -eq 0 ]; then
    log "✓✓✓ TODO OK — datos listos para análisis."
    log ""
    log "DONE"
    exit 0
else
    log "✗ Algo falló (status_seq=$status_seq, status_conc=$status_conc)"
    log "  Si fue crash de WSL: volvé a correr este script, va a continuar"
    log "  desde donde quedó gracias a -resume."
    log ""
    log "DONE_WITH_ERRORS"
    exit 1
fi
