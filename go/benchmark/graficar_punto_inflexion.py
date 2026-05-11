#!/usr/bin/env python3
"""
graficar_punto_inflexion.py

Genera las gráficas del análisis del punto de inflexión del recomendador
concurrente del proyecto CC65-PC1-202601-SEACE.

Lee:
    benchmark/punto_inflexion_resumen.csv

Genera:
    benchmark/grafico_punto_inflexion.png   -- Speedup vs Workers
    benchmark/grafico_eficiencia.png        -- Eficiencia paralela vs Workers
    benchmark/grafico_tiempo.png            -- Tiempo absoluto vs Workers

Uso:
    cd ~/CC65-PC1-202601-SEACE/go
    pip install matplotlib --user --break-system-packages
    python3 benchmark/graficar_punto_inflexion.py

Requisitos:
    Python >= 3.8
    matplotlib >= 3.5
"""

import csv
import os
import sys
import matplotlib
matplotlib.use('Agg')  # backend sin UI, funciona en WSL/servers
import matplotlib.pyplot as plt

# Baseline secuencial (media truncada del benchmark formal n=11)
TIEMPO_SECUENCIAL_BASE = 82.94


def encontrar_csv():
    """Busca el CSV resumen relativo al directorio actual.

    Funciona si el script se invoca desde:
      - benchmark/ (con CSV en mismo directorio)
      - go/ (CSV en benchmark/)
      - raíz del repo (CSV en go/benchmark/)
    """
    candidatos = [
        "punto_inflexion_resumen.csv",
        "benchmark/punto_inflexion_resumen.csv",
        "go/benchmark/punto_inflexion_resumen.csv",
    ]
    for ruta in candidatos:
        if os.path.exists(ruta):
            return ruta
    return None


def leer_csv(ruta):
    """Carga las columnas del CSV resumen en listas paralelas."""
    workers, tiempos, speedups, eficiencias = [], [], [], []
    with open(ruta, 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            workers.append(int(row['workers']))
            tiempos.append(float(row['tiempo_mediana']))
            speedups.append(float(row['speedup']))
            eficiencias.append(float(row['eficiencia_pct']))
    return workers, tiempos, speedups, eficiencias


def grafica_punto_inflexion(workers, speedups, salida):
    """Curva de speedup con punto óptimo marcado y 3 regiones sombreadas."""
    fig, ax = plt.subplots(figsize=(11, 6.5))

    # Línea principal de speedup
    ax.plot(workers, speedups, 'o-', linewidth=2.5, markersize=9,
            color='#1F4E79', label='Speedup observado', zorder=3)

    # Identificar el óptimo (máximo speedup)
    idx_optimo = speedups.index(max(speedups))
    workers_optimo = workers[idx_optimo]
    speedup_optimo = speedups[idx_optimo]

    # Resaltar el óptimo con círculo rojo
    ax.plot(workers_optimo, speedup_optimo, 'o', markersize=22,
            color='#E91E63', markerfacecolor='none', markeredgewidth=3,
            label=f'Punto óptimo ({workers_optimo} workers, {speedup_optimo:.2f}x)',
            zorder=4)

    ax.annotate(f'OPTIMO\n{speedup_optimo:.2f}x speedup',
                xy=(workers_optimo, speedup_optimo),
                xytext=(workers_optimo * 1.6, speedup_optimo - 0.7),
                fontsize=12, color='#E91E63', fontweight='bold',
                arrowprops=dict(arrowstyle='->', color='#E91E63', lw=1.5))

    # Speedup lineal ideal (referencia teórica)
    ideal_x = [w for w in workers if w <= workers_optimo]
    ax.plot(ideal_x, ideal_x, '--', alpha=0.4, color='gray',
            linewidth=1.5, label='Speedup lineal ideal (referencia)')

    # Umbral del secuencial (speedup = 1x)
    ax.axhline(y=1, color='#FF9800', linestyle=':', alpha=0.8, linewidth=2,
               label='Umbral secuencial (speedup = 1x)')

    # Sombreado de las 3 regiones de la curva
    ax.axvspan(0.7, 1.5, alpha=0.1, color='red',
               label='Region 1: Overhead negativo')
    ax.axvspan(1.5, workers_optimo, alpha=0.08, color='green',
               label='Region 2: Mejora paralela')
    ax.axvspan(workers_optimo, max(workers) * 1.1, alpha=0.08, color='orange',
               label='Region 3: Degradacion')

    # Anotar el cruce con secuencial
    # Buscar el primer punto donde speedup > 1
    cruce_idx = next((i for i, s in enumerate(speedups) if s > 1), None)
    if cruce_idx is not None and cruce_idx > 0:
        ax.annotate(f'Cruce con secuencial\n(entre {workers[cruce_idx-1]} y {workers[cruce_idx]} workers)',
                    xy=(workers[cruce_idx], speedups[cruce_idx]),
                    xytext=(workers[cruce_idx] + 1, 0.3),
                    fontsize=10, color='#FF6F00',
                    arrowprops=dict(arrowstyle='->', color='#FF6F00', lw=1.2))

    ax.set_xlabel('Numero de workers (goroutines)', fontsize=13, fontweight='bold')
    ax.set_ylabel(f'Speedup vs secuencial ({TIEMPO_SECUENCIAL_BASE}s baseline)',
                  fontsize=13, fontweight='bold')
    ax.set_title('Punto de Inflexion: Speedup vs Numero de Workers\n'
                 'Recomendador Hibrido SEACE - 1.2M registros',
                 fontsize=14, fontweight='bold')
    ax.grid(True, alpha=0.3, linestyle='-')
    ax.legend(loc='upper right', fontsize=10, framealpha=0.95)
    ax.set_xscale('log', base=2)
    ax.set_xticks(workers)
    ax.set_xticklabels(workers)
    ax.set_ylim(0, max(speedups) * 1.15)

    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


def grafica_eficiencia(workers, eficiencias, speedups, salida):
    """Barras de eficiencia paralela con código de colores por región."""
    fig, ax = plt.subplots(figsize=(11, 6))

    idx_optimo = speedups.index(max(speedups))
    workers_optimo = workers[idx_optimo]

    # Colorear barras según región de la curva
    colors = []
    for w in workers:
        if w == 1:
            colors.append('#E57373')          # rojo: overhead
        elif w <= workers_optimo:
            colors.append('#4FC3F7')          # azul: buena región
        else:
            colors.append('#FFB74D')          # naranja: degradación

    ax.bar(range(len(workers)), eficiencias, color=colors,
           edgecolor='#1F4E79', linewidth=1.5)
    ax.set_xticks(range(len(workers)))
    ax.set_xticklabels(workers)

    # Líneas de referencia
    ax.axhline(y=100, color='green', linestyle='--', alpha=0.5, linewidth=2,
               label='Eficiencia ideal (100%)')
    ax.axhline(y=50, color='orange', linestyle='--', alpha=0.5, linewidth=2,
               label='Umbral aceptable (50%)')

    # Etiqueta de porcentaje sobre cada barra
    for i, e in enumerate(eficiencias):
        ax.text(i, e + 2, f'{e:.0f}%', ha='center', fontsize=10, fontweight='bold')

    # Marcar el óptimo
    ax.text(idx_optimo, eficiencias[idx_optimo] + 10,
            'OPTIMO\n(speedup pico)',
            ha='center', fontsize=11, fontweight='bold', color='#E91E63')

    ax.set_xlabel('Numero de workers (goroutines)', fontsize=13, fontweight='bold')
    ax.set_ylabel('Eficiencia paralela (%)', fontsize=13, fontweight='bold')
    ax.set_title('Caida de Eficiencia con mas Workers (Ley de Amdahl)\n'
                 'A partir del optimo, cada worker adicional rinde menos',
                 fontsize=14, fontweight='bold')
    ax.grid(True, alpha=0.3, axis='y', linestyle='-')
    ax.legend(loc='upper right', fontsize=10)
    ax.set_ylim(0, max(eficiencias) * 1.25)

    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


def grafica_tiempo(workers, tiempos, salida):
    """Tiempo absoluto del algoritmo vs workers, con baseline secuencial."""
    fig, ax = plt.subplots(figsize=(11, 6))

    ax.plot(workers, tiempos, 'o-', linewidth=2.5, markersize=9, color='#9C27B0')
    ax.fill_between(workers, tiempos, alpha=0.2, color='#9C27B0')

    # Línea horizontal del tiempo secuencial
    ax.axhline(y=TIEMPO_SECUENCIAL_BASE, color='red', linestyle='--',
               alpha=0.7, linewidth=2,
               label=f'Tiempo secuencial ({TIEMPO_SECUENCIAL_BASE}s baseline)')

    # Marcar el mínimo (más rápido)
    idx_min = tiempos.index(min(tiempos))
    workers_min = workers[idx_min]
    tiempo_min = tiempos[idx_min]

    ax.plot(workers_min, tiempo_min, 'o', markersize=22,
            color='#E91E63', markerfacecolor='none', markeredgewidth=3)
    ax.annotate(f'Minimo: {tiempo_min:.2f}s\n({workers_min} workers)',
                xy=(workers_min, tiempo_min),
                xytext=(workers_min * 1.5, tiempo_min + 20),
                fontsize=11, color='#E91E63', fontweight='bold',
                arrowprops=dict(arrowstyle='->', color='#E91E63', lw=1.5))

    ax.set_xlabel('Numero de workers (goroutines)', fontsize=13, fontweight='bold')
    ax.set_ylabel('Tiempo del algoritmo (segundos)', fontsize=13, fontweight='bold')
    ax.set_title('Tiempo de ejecucion vs Numero de Workers',
                 fontsize=14, fontweight='bold')
    ax.grid(True, alpha=0.3)
    ax.legend(loc='upper right', fontsize=11)
    ax.set_xscale('log', base=2)
    ax.set_xticks(workers)
    ax.set_xticklabels(workers)

    plt.tight_layout()
    plt.savefig(salida, dpi=150, bbox_inches='tight', facecolor='white')
    plt.close()
    print(f"  Generado: {salida}")


def main():
    print("=== Generador de graficas - Punto de inflexion CC65 PC2 ===\n")

    ruta_csv = encontrar_csv()
    if ruta_csv is None:
        print("ERROR: no se encontro punto_inflexion_resumen.csv")
        print("Buscado en:")
        print("  - ./punto_inflexion_resumen.csv")
        print("  - ./benchmark/punto_inflexion_resumen.csv")
        print("  - ./go/benchmark/punto_inflexion_resumen.csv")
        print("\nEjecuta primero el analisis del punto de inflexion:")
        print("  cd go && go run ./benchmark/punto_inflexion/")
        sys.exit(1)

    print(f"CSV de entrada: {ruta_csv}")
    workers, tiempos, speedups, eficiencias = leer_csv(ruta_csv)
    print(f"Datos cargados: {len(workers)} configuraciones de workers")
    print(f"Baseline secuencial: {TIEMPO_SECUENCIAL_BASE}s")
    print(f"Mejor speedup observado: {max(speedups):.2f}x con {workers[speedups.index(max(speedups))]} workers")
    print()

    # Directorio de salida (mismo que el CSV)
    dir_salida = os.path.dirname(ruta_csv) or "."
    print(f"Directorio de salida: {dir_salida}/\n")

    print("Generando graficas:")
    grafica_punto_inflexion(workers, speedups,
                            os.path.join(dir_salida, "grafico_punto_inflexion.png"))
    grafica_eficiencia(workers, eficiencias, speedups,
                       os.path.join(dir_salida, "grafico_eficiencia.png"))
    grafica_tiempo(workers, tiempos,
                   os.path.join(dir_salida, "grafico_tiempo.png"))

    print("\nListo. Insertar las graficas en las secciones 11 y 12 del informe.")


if __name__ == "__main__":
    main()
