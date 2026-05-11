// Análisis del PUNTO DE INFLEXIÓN: ejecuta el binario concurrente variando
// el número de workers (1, 2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128) y
// mide el tiempo del algoritmo para cada configuración. Toma 3 corridas por
// valor de workers y usa la mediana.
//
// Objetivo: demostrar en qué cantidad de workers el speedup llega a su
// máximo y a partir de cuál empieza a degradarse (por overhead de
// scheduling, contención de cache, oversubscription).
//
// Genera dos CSV:
//   benchmark/punto_inflexion_crudo.csv     (cada corrida individual)
//   benchmark/punto_inflexion_resumen.csv   (mediana + speedup + eficiencia)
package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"time"
)

// Baseline secuencial: media truncada medida en el benchmark previo.
const tiempoSecuencialBase = 82.94

type medicion struct {
	workers int
	run     int
	tiempo  float64
}

type resumen struct {
	workers    int
	tiempo     float64
	speedup    float64
	eficiencia float64
}

// rxAlgo extrae "Tiempo del algoritmo:     12.39s" del output del binario.
// time.ParseDuration acepta tanto "12.39s" como "1m13.5s".
var rxAlgo = regexp.MustCompile(`Tiempo del algoritmo:\s+(\S+)`)

func extraerTiempo(output string) float64 {
	matches := rxAlgo.FindStringSubmatch(output)
	if len(matches) < 2 {
		return 0
	}
	d, err := time.ParseDuration(matches[1])
	if err != nil {
		return 0
	}
	return d.Seconds()
}

// ajustarCwd lleva el cwd a go/ (donde vive ./bin/concurrente).
// Funciona si el binario se invoca desde go/ o desde go/benchmark/punto_inflexion/.
func ajustarCwd() {
	for i := 0; i < 4; i++ {
		if _, err := os.Stat("bin/concurrente"); err == nil {
			return
		}
		if err := os.Chdir(".."); err != nil {
			return
		}
	}
}

func main() {
	ajustarCwd()

	workersValues := []int{1, 2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128}
	corridasPorValor := 3
	rutaBinario := "./bin/concurrente"

	if _, err := os.Stat(rutaBinario); err != nil {
		log.Fatalf("No se encontró %s. Compilá primero: go build -o bin/concurrente ./concurrente/", rutaBinario)
	}

	log.Println("=== ANÁLISIS DE PUNTO DE INFLEXIÓN ===")
	log.Printf("CPUs disponibles: %d", runtime.NumCPU())
	log.Printf("Workers a probar: %v", workersValues)
	log.Printf("Corridas por valor: %d", corridasPorValor)
	log.Printf("Total ejecuciones: %d (+ 1 warmup)", len(workersValues)*corridasPorValor)
	log.Printf("Baseline secuencial: %.2fs", tiempoSecuencialBase)
	log.Println()

	// Warmup: 1 corrida descartada para calentar el page cache del SO.
	log.Println("Calentando caché del SO (1 corrida descartada con workers=NumCPU)...")
	warmupCmd := exec.Command(rutaBinario, fmt.Sprintf("-workers=%d", runtime.NumCPU()))
	if err := warmupCmd.Run(); err != nil {
		log.Printf("[WARN] warmup falló: %v", err)
	} else {
		log.Println("Warmup OK.")
	}
	log.Println()

	var todos []medicion
	saltarRestantes := false

	for _, w := range workersValues {
		if saltarRestantes {
			log.Printf("--- Workers = %d: SALTADO (tiempo excedió 300s en config previa) ---", w)
			continue
		}
		log.Printf("--- Workers = %d ---", w)
		var tiemposLocales []float64
		for r := 1; r <= corridasPorValor; r++ {
			cmd := exec.Command(rutaBinario, fmt.Sprintf("-workers=%d", w))
			start := time.Now()
			output, err := cmd.CombinedOutput()
			wallTime := time.Since(start).Seconds()

			if err != nil {
				log.Printf("  Run %d: ERROR: %v", r, err)
				continue
			}

			t := extraerTiempo(string(output))
			if t == 0 {
				t = wallTime
			}

			log.Printf("  Run %d/%d: algoritmo=%.2fs  wall=%.2fs", r, corridasPorValor, t, wallTime)
			todos = append(todos, medicion{workers: w, run: r, tiempo: t})
			tiemposLocales = append(tiemposLocales, t)

			// Salvaguarda: si workers altos pasaron 300s, saltar los siguientes valores.
			if t > 300 {
				log.Printf("  [SAFETY] tiempo > 300s; saltando configuraciones con más workers")
				saltarRestantes = true
				break
			}
		}
	}

	// Calcular resumen por workers (mediana de las corridas).
	var resumenes []resumen
	for _, w := range workersValues {
		var tiempos []float64
		for _, m := range todos {
			if m.workers == w {
				tiempos = append(tiempos, m.tiempo)
			}
		}
		if len(tiempos) == 0 {
			continue
		}
		sort.Float64s(tiempos)
		mediana := tiempos[len(tiempos)/2]
		sp := tiempoSecuencialBase / mediana
		ef := sp / float64(w) * 100
		resumenes = append(resumenes, resumen{w, mediana, sp, ef})
	}

	imprimirTabla(resumenes)
	guardarCSV(todos, resumenes)
}

func imprimirTabla(rs []resumen) {
	fmt.Println()
	fmt.Println("================== PUNTO DE INFLEXIÓN ==================")
	fmt.Println("+----------+----------+-----------+-------------+")
	fmt.Println("| Workers  | Tiempo   | Speedup   | Eficiencia  |")
	fmt.Println("+----------+----------+-----------+-------------+")

	// Encontrar el mejor speedup para marcarlo.
	var mejorSp float64
	var mejorW int
	for _, r := range rs {
		if r.speedup > mejorSp {
			mejorSp = r.speedup
			mejorW = r.workers
		}
	}

	for _, r := range rs {
		marca := ""
		if r.workers == mejorW {
			marca = "  <- ÓPTIMO"
		}
		fmt.Printf("| %8d | %7.2fs | %8.2fx | %10.1f%% |%s\n",
			r.workers, r.tiempo, r.speedup, r.eficiencia, marca)
	}
	fmt.Println("+----------+----------+-----------+-------------+")
	fmt.Printf("\n  >>> PUNTO ÓPTIMO: workers=%d con speedup %.2fx\n", mejorW, mejorSp)
	fmt.Printf("  >>> Baseline secuencial: %.2fs\n\n", tiempoSecuencialBase)
}

func guardarCSV(crudos []medicion, rs []resumen) {
	if err := os.MkdirAll("benchmark", 0o755); err != nil {
		log.Printf("[WARN] no se pudo crear benchmark/: %v", err)
		return
	}

	// CSV de datos crudos (cada corrida individual).
	f1, err := os.Create("benchmark/punto_inflexion_crudo.csv")
	if err != nil {
		log.Printf("[WARN] error creando csv crudo: %v", err)
		return
	}
	defer f1.Close()
	w1 := csv.NewWriter(f1)
	if err := w1.Write([]string{"workers", "run", "tiempo_segundos"}); err != nil {
		log.Printf("[WARN] error escribiendo header crudo: %v", err)
		return
	}
	for _, m := range crudos {
		w1.Write([]string{
			strconv.Itoa(m.workers),
			strconv.Itoa(m.run),
			fmt.Sprintf("%.4f", m.tiempo),
		})
	}
	w1.Flush()

	// CSV resumen (mediana + speedup + eficiencia).
	f2, err := os.Create("benchmark/punto_inflexion_resumen.csv")
	if err != nil {
		log.Printf("[WARN] error creando csv resumen: %v", err)
		return
	}
	defer f2.Close()
	w2 := csv.NewWriter(f2)
	if err := w2.Write([]string{"workers", "tiempo_mediana", "speedup", "eficiencia_pct"}); err != nil {
		log.Printf("[WARN] error escribiendo header resumen: %v", err)
		return
	}
	for _, r := range rs {
		w2.Write([]string{
			strconv.Itoa(r.workers),
			fmt.Sprintf("%.4f", r.tiempo),
			fmt.Sprintf("%.4f", r.speedup),
			fmt.Sprintf("%.2f", r.eficiencia),
		})
	}
	w2.Flush()

	log.Println("CSVs guardados:")
	log.Println("  benchmark/punto_inflexion_crudo.csv")
	log.Println("  benchmark/punto_inflexion_resumen.csv")
}
