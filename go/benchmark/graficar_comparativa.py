#!/usr/bin/env python3
"""
graficar_comparativa.py

Genera las gráficas comparativas del benchmark de 100 corridas secuencial
vs 100 corridas concurrente del proyecto CC65-PC1-202601-SEACE.

Lee:
    benchmark/secuencial_crudo.csv
    benchmark/concurrente_crudo.csv
    benchmark/secuencial_resumen.csv
    benchmark/concurrente_resumen.csv

Genera (en la misma carpeta de los CSV):
    grafico_distribucion.png          box plot + histograma de tiempos
    grafico_tiempo_por_corrida.png    línea con las 100 corridas
    grafico_speedup.png               bar comparativo + card del speedup
    grafico_recursos.png              CPU% y memoria comparados
    grafico_resumen.png               dashboard 2x2 con todo lo clave

Uso:
    cd ~/CC65-PC1-202601-SEACE/go
    pip install matplotlib --user --break-system-packages
    python3 benchmark/graficar_comparativa.py

Requisitos:
    Python >= 3.8
    matplotlib >= 3.5
"""

import csv
import os
import sys
import statistics
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt

# Colores consistentes en todas las gráficas
COL_SEQ  = '#FF8A65'   # naranja salmón = secuencial
COL_CONC = '#4FC3F7'   # azul claro     = concurrente
COL_REF  = '#1F4E79'   # azul oscuro    = referencias / títulos
COL_HI   = '#E91E63'   # rosa fuerte    = highlights


def encontrar_csvs():
    """Busca los CSVs en ubicaciones razonables."""
    for d in ["", "benchmark/", "go/benchmark/"]:
        seq = d + "secuencial_crudo.csv"
        conc = d + "concurrente_crudo.csv"
        if os.path.exists(seq) and os.path.exists(conc):
            return seq, conc, d if d else "."
    return None, None, None


def leer_csv_crudo(ruta):
    """Lee un CSV crudo y devuelve dict {columna: [valores]}."""
    cols = {}
    with open(ruta, 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            for k, v in row.items():
                if k not in cols:
                    cols[k] = []
                try:
                    cols[k].append(float(v))
                except ValueError:
                    cols[k].append(v)
    return cols


def leer_csv_resumen(ruta):
    """Lee un CSV resumen (metrica;valor) y devuelve dict."""
    res = {}
    if not os.path.exists(ruta):
        return res
    with open(ruta, 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            try:
                res[row['metrica']] = float(row['valor'])
            except (KeyError, ValueError):
                pass
    return res


def media_truncada(valores, porcentaje=20):
    """Igual cálculo que el benchmark de Go: descarta porcentaje % top y bottom."""
    if not valores:
        return 0.0
    sorted_v = sorted(valores)
    n = len(sorted_v)
    descartar = n * porcentaje // 100
    if descartar * 2 >= n:
        return statistics.median(valores)
    return statistics.mean(sorted_v[descartar:n - descartar])


# ────────────────────────────────────────────────────────────────────
# Gráfica 1: distribución (box plot + histograma)
# ────────────────────────────────────────────────────────────────────
def grafica_distribucion(times_seq, times_conc, salida):
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(14, 6))

    # Box plot
    bp = ax1.boxplot([times_seq, times_conc],
                     tick_labels=['Secuencial', 'Concurrente'],
                     patch_artist=True, widths=0.55)
    bp['boxes'][0].set_facecolor(COL_SEQ)
    bp['boxes'][1].set_facecolor(COL_CONC)
    for el in ['whiskers', 'caps', 'medians']:
        for line in bp[el]:
            line.set_linewidth(1.8)
    ax1.set_ylabel('Tiempo del algoritmo (segundos)', fontsize=12, fontweight='bold')
    ax1.set_title('Distribucion de tiempos (100 corridas)', fontsize=13, fontweight='bold')
    ax1.grid(True, alpha=0.3, axis='y')

    # Anotar mediana
    med_seq = statistics.median(times_seq)
    med_conc = statistics.median(times_conc)
    ax1.text(1, med_seq, f' mediana {med_seq:.2f}s', va='center', fontsize=10)
    ax1.text(2, med_conc, f' mediana {med_conc:.2f}s', va='center', fontsize=10)

    # Histograma overlapping
    ax2.hist(times_seq, bins=25, alpha=0.6, color=COL_SEQ,
             label=f'Secuencial (n={len(times_seq)})', edgecolor='black', linewidth=0.5)
    ax2.hist(times_conc, bins=25, alpha=0.6, color=COL_CONC,
             label=f'Concurrente (n={len(times_conc)})', edgecolor='black', linewidth=0.5)
    ax2.set_xlabel('Tiempo (segundos)', fontsize=12, fontweight='bold')
    ax2.set_ylabel('Frecuencia (corridas)', fontsize=12, fontweight='bold')
    ax2.set_title('Histograma comparativo', fontsize=13, fontweight='bold')
    ax2.legend(loc='upper right', fontsize=11)
    ax2.grid(True, alpha=0.3, axis='y')

    plt.suptitle('Comparativa de distribuciones — Secuencial vs Concurrente',
                 fontsize=14, fontweight='bold', y=1.02)
    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


# ────────────────────────────────────────────────────────────────────
# Gráfica 2: tiempo por corrida (línea de las 100)
# ────────────────────────────────────────────────────────────────────
def grafica_tiempo_por_corrida(times_seq, times_conc, salida):
    fig, ax = plt.subplots(figsize=(14, 6))

    x_seq = list(range(1, len(times_seq) + 1))
    x_conc = list(range(1, len(times_conc) + 1))

    ax.plot(x_seq, times_seq, '-', color=COL_SEQ, alpha=0.4, linewidth=1)
    ax.plot(x_seq, times_seq, 'o', color=COL_SEQ, markersize=4,
            label=f'Secuencial (mediana {statistics.median(times_seq):.2f}s)')

    ax.plot(x_conc, times_conc, '-', color=COL_CONC, alpha=0.4, linewidth=1)
    ax.plot(x_conc, times_conc, 's', color=COL_CONC, markersize=4,
            label=f'Concurrente (mediana {statistics.median(times_conc):.2f}s)')

    # Líneas de mediana
    ax.axhline(statistics.median(times_seq), color=COL_SEQ, linestyle='--',
               alpha=0.6, linewidth=1.5)
    ax.axhline(statistics.median(times_conc), color=COL_CONC, linestyle='--',
               alpha=0.6, linewidth=1.5)

    ax.set_xlabel('Numero de corrida', fontsize=12, fontweight='bold')
    ax.set_ylabel('Tiempo del algoritmo (segundos)', fontsize=12, fontweight='bold')
    ax.set_title('Tiempo por corrida — 100 corridas independientes\n'
                 'Escala logaritmica en Y para visualizar ambos modos',
                 fontsize=13, fontweight='bold')
    ax.legend(loc='upper right', fontsize=11)
    ax.set_yscale('log')
    ax.grid(True, alpha=0.3, which='both')

    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


# ────────────────────────────────────────────────────────────────────
# Gráfica 3: speedup (bar + card grande)
# ────────────────────────────────────────────────────────────────────
def grafica_speedup(times_seq, times_conc, salida):
    media_seq = media_truncada(times_seq)
    media_conc = media_truncada(times_conc)
    speedup = media_seq / media_conc

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(14, 6.5),
                                    gridspec_kw={'width_ratios': [1.1, 1]})

    # Bar plot de tiempos
    bars = ax1.bar(['Secuencial', 'Concurrente'], [media_seq, media_conc],
                   color=[COL_SEQ, COL_CONC], edgecolor='black', width=0.55, linewidth=1.5)
    for bar, t in zip(bars, [media_seq, media_conc]):
        ax1.text(bar.get_x() + bar.get_width() / 2, bar.get_height() + media_seq * 0.02,
                 f'{t:.2f}s', ha='center', fontsize=15, fontweight='bold')

    # Flecha de mejora
    ax1.annotate('', xy=(1, media_conc + 1), xytext=(0, media_seq - 1),
                 arrowprops=dict(arrowstyle='->', color=COL_HI, lw=2))
    ax1.text(0.5, (media_seq + media_conc) / 2, f'-{(1-1/speedup)*100:.0f}% tiempo',
             ha='center', fontsize=12, color=COL_HI, fontweight='bold',
             bbox=dict(boxstyle='round', facecolor='white', edgecolor=COL_HI))

    ax1.set_ylabel('Tiempo media truncada 20% (segundos)', fontsize=12, fontweight='bold')
    ax1.set_title('Tiempo de ejecucion del algoritmo\n100 corridas — media truncada al 20%',
                  fontsize=13, fontweight='bold')
    ax1.grid(True, alpha=0.3, axis='y')

    # Speedup card
    ax2.axis('off')
    ax2.text(0.5, 0.78, f'{speedup:.2f}×', ha='center', fontsize=90,
             fontweight='bold', color=COL_REF, transform=ax2.transAxes)
    ax2.text(0.5, 0.52, 'SPEEDUP', ha='center', fontsize=24,
             fontweight='bold', color='#666', transform=ax2.transAxes)
    ax2.text(0.5, 0.42, f'{media_seq:.2f}s  /  {media_conc:.2f}s',
             ha='center', fontsize=16, color='#666', transform=ax2.transAxes)
    ax2.text(0.5, 0.32, 'media truncada al 20%',
             ha='center', fontsize=12, color='#999', style='italic',
             transform=ax2.transAxes)
    ax2.text(0.5, 0.18, f'sobre {len(times_seq)} corridas independientes',
             ha='center', fontsize=11, color='#999', transform=ax2.transAxes)

    plt.suptitle('Speedup final — Secuencial vs Concurrente',
                 fontsize=15, fontweight='bold', y=1.01)
    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


# ────────────────────────────────────────────────────────────────────
# Gráfica 4: recursos (CPU% y memoria)
# ────────────────────────────────────────────────────────────────────
def grafica_recursos(seq_data, conc_data, salida):
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(14, 6))

    # CPU%
    cpu_seq = statistics.mean(seq_data['cpu_percent'])
    cpu_conc = statistics.mean(conc_data['cpu_percent'])
    cores_seq = cpu_seq / 100
    cores_conc = cpu_conc / 100

    bars1 = ax1.bar(['Secuencial', 'Concurrente'], [cpu_seq, cpu_conc],
                    color=[COL_SEQ, COL_CONC], edgecolor='black', width=0.55, linewidth=1.5)
    for bar, v, cores in zip(bars1, [cpu_seq, cpu_conc], [cores_seq, cores_conc]):
        ax1.text(bar.get_x() + bar.get_width() / 2, bar.get_height() + cpu_conc * 0.02,
                 f'{v:.0f}%\n({cores:.1f} cores)', ha='center',
                 fontsize=13, fontweight='bold')

    ax1.axhline(100, color='red', linestyle='--', alpha=0.5, linewidth=1.5,
                label='100 % = 1 core ocupado')
    ax1.axhline(1600, color='gray', linestyle=':', alpha=0.5, linewidth=1,
                label='1600 % = 16 hilos logicos (max teorico)')
    ax1.set_ylabel('Uso de CPU promedio (%)', fontsize=12, fontweight='bold')
    ax1.set_title('Uso de CPU promedio\n100 corridas — capturado con /usr/bin/time -v',
                  fontsize=13, fontweight='bold')
    ax1.legend(loc='upper left', fontsize=10)
    ax1.grid(True, alpha=0.3, axis='y')

    # Memoria RSS
    mem_seq = statistics.mean(seq_data['mem_pico_mb'])
    mem_conc = statistics.mean(conc_data['mem_pico_mb'])
    delta_pct = (1 - mem_conc / mem_seq) * 100

    bars2 = ax2.bar(['Secuencial', 'Concurrente'], [mem_seq, mem_conc],
                    color=[COL_SEQ, COL_CONC], edgecolor='black', width=0.55, linewidth=1.5)
    for bar, v in zip(bars2, [mem_seq, mem_conc]):
        ax2.text(bar.get_x() + bar.get_width() / 2, bar.get_height() + mem_seq * 0.02,
                 f'{v:.0f} MB', ha='center', fontsize=14, fontweight='bold')

    # Flecha de mejora
    ax2.annotate('', xy=(1, mem_conc + 10), xytext=(0, mem_seq - 10),
                 arrowprops=dict(arrowstyle='->', color=COL_HI, lw=2))
    ax2.text(0.5, (mem_seq + mem_conc) / 2,
             f'-{delta_pct:.0f}% memoria',
             ha='center', fontsize=12, color=COL_HI, fontweight='bold',
             bbox=dict(boxstyle='round', facecolor='white', edgecolor=COL_HI))

    ax2.set_ylabel('Memoria pico promedio (MB)', fontsize=12, fontweight='bold')
    ax2.set_title('Memoria RSS pico promedio\n100 corridas — capturado con /usr/bin/time -v',
                  fontsize=13, fontweight='bold')
    ax2.grid(True, alpha=0.3, axis='y')

    plt.suptitle('Uso de recursos: secuencial vs concurrente',
                 fontsize=15, fontweight='bold', y=1.02)
    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


# ────────────────────────────────────────────────────────────────────
# Gráfica 5: dashboard resumen (2x2)
# ────────────────────────────────────────────────────────────────────
def grafica_resumen(seq_data, conc_data, salida):
    times_seq = seq_data['tiempo_algoritmo_s']
    times_conc = conc_data['tiempo_algoritmo_s']
    media_seq = media_truncada(times_seq)
    media_conc = media_truncada(times_conc)
    speedup = media_seq / media_conc

    fig, axes = plt.subplots(2, 2, figsize=(14, 10))

    # (0,0) Box plot
    bp = axes[0, 0].boxplot([times_seq, times_conc],
                            tick_labels=['Secuencial', 'Concurrente'],
                            patch_artist=True, widths=0.55)
    bp['boxes'][0].set_facecolor(COL_SEQ)
    bp['boxes'][1].set_facecolor(COL_CONC)
    axes[0, 0].set_ylabel('Tiempo (s)', fontweight='bold')
    axes[0, 0].set_title('Distribucion de tiempos', fontweight='bold', fontsize=12)
    axes[0, 0].grid(True, alpha=0.3, axis='y')

    # (0,1) Histograma
    axes[0, 1].hist(times_seq, bins=20, alpha=0.6, color=COL_SEQ,
                    label='Secuencial', edgecolor='black', linewidth=0.5)
    axes[0, 1].hist(times_conc, bins=20, alpha=0.6, color=COL_CONC,
                    label='Concurrente', edgecolor='black', linewidth=0.5)
    axes[0, 1].set_xlabel('Tiempo (s)', fontweight='bold')
    axes[0, 1].set_ylabel('Frecuencia', fontweight='bold')
    axes[0, 1].set_title('Histograma comparativo', fontweight='bold', fontsize=12)
    axes[0, 1].legend(fontsize=10)
    axes[0, 1].grid(True, alpha=0.3, axis='y')

    # (1,0) CPU + memoria comparados
    cpu_seq = statistics.mean(seq_data['cpu_percent'])
    cpu_conc = statistics.mean(conc_data['cpu_percent'])
    mem_seq = statistics.mean(seq_data['mem_pico_mb'])
    mem_conc = statistics.mean(conc_data['mem_pico_mb'])

    ax_cpu = axes[1, 0]
    bars = ax_cpu.bar(['Secuencial', 'Concurrente'], [cpu_seq, cpu_conc],
                      color=[COL_SEQ, COL_CONC], edgecolor='black', width=0.45, linewidth=1.5)
    for bar, v in zip(bars, [cpu_seq, cpu_conc]):
        ax_cpu.text(bar.get_x() + bar.get_width() / 2, bar.get_height() + cpu_conc * 0.02,
                    f'{v:.0f}%', ha='center', fontweight='bold', fontsize=12)
    ax_cpu.set_ylabel('CPU promedio (%)', fontweight='bold')
    ax_cpu.set_title('Uso de CPU promedio', fontweight='bold', fontsize=12)
    ax_cpu.grid(True, alpha=0.3, axis='y')

    # (1,1) Speedup card
    axes[1, 1].axis('off')
    axes[1, 1].text(0.5, 0.75, f'{speedup:.2f}×', ha='center', fontsize=70,
                    fontweight='bold', color=COL_REF, transform=axes[1, 1].transAxes)
    axes[1, 1].text(0.5, 0.55, 'SPEEDUP', ha='center', fontsize=20,
                    fontweight='bold', color='#666', transform=axes[1, 1].transAxes)
    axes[1, 1].text(0.5, 0.45, f'(media truncada 20%)',
                    ha='center', fontsize=11, color='#999', style='italic',
                    transform=axes[1, 1].transAxes)
    axes[1, 1].text(0.5, 0.32, f'Tiempo:  {media_seq:.2f}s → {media_conc:.2f}s',
                    ha='center', fontsize=12, transform=axes[1, 1].transAxes)
    axes[1, 1].text(0.5, 0.22, f'Memoria: {mem_seq:.0f} MB → {mem_conc:.0f} MB',
                    ha='center', fontsize=12, transform=axes[1, 1].transAxes)
    axes[1, 1].text(0.5, 0.12, f'CPU:     {cpu_seq:.0f}% → {cpu_conc:.0f}%',
                    ha='center', fontsize=12, transform=axes[1, 1].transAxes)

    plt.suptitle(f'Resumen comparativo — secuencial vs concurrente '
                 f'({len(times_seq)} corridas c/u)',
                 fontsize=15, fontweight='bold', y=0.99)
    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


def main():
    print("=== Generador de graficas — Benchmark 100 corridas CC65 PC2 ===\n")

    ruta_seq, ruta_conc, dir_salida = encontrar_csvs()
    if ruta_seq is None:
        print("ERROR: no se encontraron los CSVs crudos.")
        print("Buscado en: ./, ./benchmark/, ./go/benchmark/")
        print("\nEjecuta primero los benchmarks:")
        print("  cd ~/CC65-PC1-202601-SEACE/go && ./correr_benchmarks.sh")
        sys.exit(1)

    print(f"CSV secuencial:  {ruta_seq}")
    print(f"CSV concurrente: {ruta_conc}")

    seq_data = leer_csv_crudo(ruta_seq)
    conc_data = leer_csv_crudo(ruta_conc)
    times_seq = seq_data['tiempo_algoritmo_s']
    times_conc = conc_data['tiempo_algoritmo_s']

    print(f"\nCorridas leídas: secuencial={len(times_seq)}, concurrente={len(times_conc)}")

    if not times_seq or not times_conc:
        print("ERROR: alguno de los CSVs está vacío.")
        sys.exit(1)

    media_seq = media_truncada(times_seq)
    media_conc = media_truncada(times_conc)
    speedup = media_seq / media_conc
    cpu_seq = statistics.mean(seq_data['cpu_percent'])
    cpu_conc = statistics.mean(conc_data['cpu_percent'])
    mem_seq = statistics.mean(seq_data['mem_pico_mb'])
    mem_conc = statistics.mean(conc_data['mem_pico_mb'])

    print()
    print(f"Media truncada 20%:")
    print(f"  Secuencial:  {media_seq:.2f}s")
    print(f"  Concurrente: {media_conc:.2f}s")
    print(f"  SPEEDUP:     {speedup:.2f}×")
    print()
    print(f"Recursos:")
    print(f"  CPU%   seq/conc:  {cpu_seq:.0f}%  /  {cpu_conc:.0f}%  ({cpu_conc/cpu_seq:.1f}× más CPU)")
    print(f"  Mem MB seq/conc:  {mem_seq:.0f}  /  {mem_conc:.0f}  ({(1-mem_conc/mem_seq)*100:.0f}% menos memoria)")
    print()
    print(f"Directorio de salida: {dir_salida}\n")

    print("Generando gráficas:")
    grafica_distribucion(times_seq, times_conc,
                          os.path.join(dir_salida, "grafico_distribucion.png"))
    grafica_tiempo_por_corrida(times_seq, times_conc,
                                os.path.join(dir_salida, "grafico_tiempo_por_corrida.png"))
    grafica_speedup(times_seq, times_conc,
                     os.path.join(dir_salida, "grafico_speedup.png"))
    grafica_recursos(seq_data, conc_data,
                      os.path.join(dir_salida, "grafico_recursos.png"))
    grafica_resumen(seq_data, conc_data,
                     os.path.join(dir_salida, "grafico_resumen.png"))

    print("\nListo. Insertar las gráficas en el informe.")


if __name__ == "__main__":
    main()
