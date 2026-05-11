// Benchmark SOLO del binario CONCURRENTE.
//
// Por indicación del profesor: el benchmark del concurrente corre EN UN
// ARCHIVO SEPARADO del secuencial, para evitar que una sola corrida mezcle
// los dos modos. Acá se ejecutan 100 corridas (configurable con -n) del
// binario concurrente y se reporta: tiempo del algoritmo, memoria pico
// (RSS), uso de CPU (%), tiempo de usuario, tiempo de sistema y
// estadísticas de scheduling.
//
// Por defecto usa runtime.NumCPU() workers (el binario lo elige internamente
// salvo que se pase -workers; acá invocamos sin flag para que use NumCPU).
//
// Genera dos archivos en benchmark/:
//   concurrente_crudo.csv     — una fila por corrida con todas las métricas
//   concurrente_resumen.csv   — estadísticas agregadas
package main

import (
	"bytes"
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	NUM_EJECUCIONES_DEFAULT = 100
	PORCENTAJE_TRUNCADO     = 20
	RUTA_BINARIO            = "./bin/concurrente"
	RUTA_CSV_CRUDO          = "benchmark/concurrente_crudo.csv"
	RUTA_CSV_RESUMEN        = "benchmark/concurrente_resumen.csv"
)

var (
	flagN         = flag.Int("n", NUM_EJECUCIONES_DEFAULT, "número de corridas")
	flagSinWarmup = flag.Bool("nowarmup", false, "saltar la corrida de calentamiento")
	flagWorkers   = flag.Int("workers", 0, "workers a usar en el binario concurrente (0 = default NumCPU)")
)

// ResultadoEjecucion captura TODAS las métricas de una sola corrida.
type ResultadoEjecucion struct {
	NumEjecucion    int
	TiempoAlgoritmo time.Duration
	TiempoWall      time.Duration
	UserTime        float64
	SysTime         float64
	CPUPercent      uint64
	MemPicoKB       uint64
	CtxVoluntary    uint64
	CtxInvoluntary  uint64
	PageFaultsMinor uint64
}

func main() {
	flag.Parse()
	log.Println("==========================================")
	log.Println("=== BENCHMARK — SOLO MODO CONCURRENTE ===")
	log.Println("==========================================")
	log.Printf("Corridas: %d", *flagN)
	log.Printf("Truncado: %d%% top + %d%% bottom para la media truncada", PORCENTAJE_TRUNCADO, PORCENTAJE_TRUNCADO)
	if *flagWorkers > 0 {
		log.Printf("Workers en el binario: %d (forzado por flag)", *flagWorkers)
	} else {
		log.Printf("Workers en el binario: default runtime.NumCPU() = %d", runtime.NumCPU())
	}
	log.Printf("Tiempo estimado: %.0f min (≈ %.1f s por corrida)", float64(*flagN)*14.0/60.0, 14.0)
	log.Println()

	ajustarCwd()

	if _, err := os.Stat(RUTA_BINARIO); err != nil {
		log.Fatalf("No se encontró %s. Compilá primero: go build -o bin/concurrente ./concurrente/", RUTA_BINARIO)
	}

	if !*flagSinWarmup {
		log.Println("Calentando caché del SO (1 corrida descartada)...")
		if _, err := EjecutarBinario(RUTA_BINARIO, 0); err != nil {
			log.Printf("[WARN] warmup falló: %v", err)
		}
	}

	log.Println()
	log.Printf("--- Iniciando %d corridas del binario concurrente ---", *flagN)
	resultados := make([]ResultadoEjecucion, 0, *flagN)
	tInicioTotal := time.Now()
	for i := 1; i <= *flagN; i++ {
		r, err := EjecutarBinario(RUTA_BINARIO, i)
		if err != nil {
			log.Printf("[ERROR] corrida %d falló: %v", i, err)
			continue
		}
		log.Printf("  Corrida %d/%d: %v  |  CPU %d%%  |  RSS %.0f MB",
			i, *flagN, r.TiempoAlgoritmo, r.CPUPercent, float64(r.MemPicoKB)/1024)
		resultados = append(resultados, r)
	}
	log.Printf("--- Fin de %d corridas. Tiempo total: %v ---", *flagN, time.Since(tInicioTotal))

	if len(resultados) == 0 {
		log.Fatal("Ninguna corrida exitosa.")
	}

	resumen := calcularResumen(resultados)
	fmt.Println(GenerarReporte(resumen, len(resultados)))

	if err := GuardarCSVCrudo(resultados, RUTA_CSV_CRUDO); err != nil {
		log.Printf("[WARN] error guardando crudo: %v", err)
	} else {
		log.Printf("CSV de datos crudos:    %s", RUTA_CSV_CRUDO)
	}
	if err := GuardarCSVResumen(resumen, len(resultados), RUTA_CSV_RESUMEN); err != nil {
		log.Printf("[WARN] error guardando resumen: %v", err)
	} else {
		log.Printf("CSV de estadísticas:    %s", RUTA_CSV_RESUMEN)
	}
}

// EjecutarBinario corre el binario bajo /usr/bin/time -v y devuelve todas
// las métricas. Si flagWorkers > 0, pasa -workers=N al binario.
func EjecutarBinario(ruta string, numCorrida int) (ResultadoEjecucion, error) {
	var stdoutBuf, stderrBuf bytes.Buffer
	var args []string
	if _, err := os.Stat("/usr/bin/time"); err == nil {
		args = append(args, "-v", ruta)
	}
	if *flagWorkers > 0 {
		args = append(args, fmt.Sprintf("-workers=%d", *flagWorkers))
	}
	var cmd *exec.Cmd
	if len(args) > 0 && args[0] == "-v" {
		cmd = exec.Command("/usr/bin/time", args...)
	} else if *flagWorkers > 0 {
		cmd = exec.Command(ruta, fmt.Sprintf("-workers=%d", *flagWorkers))
	} else {
		cmd = exec.Command(ruta)
	}
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	tInicio := time.Now()
	err := cmd.Run()
	tiempoWall := time.Since(tInicio)
	if err != nil {
		return ResultadoEjecucion{}, fmt.Errorf("ejecutando %s: %w", ruta, err)
	}

	salida := stdoutBuf.String() + stderrBuf.String()
	tiempoAlgo, err := parseAlgoritmoTime(salida)
	if err != nil {
		return ResultadoEjecucion{}, fmt.Errorf("parseando tiempo: %w", err)
	}

	return ResultadoEjecucion{
		NumEjecucion:    numCorrida,
		TiempoAlgoritmo: tiempoAlgo,
		TiempoWall:      tiempoWall,
		UserTime:        extraerFloat(rxUser, stderrBuf.String()),
		SysTime:         extraerFloat(rxSys, stderrBuf.String()),
		CPUPercent:      extraerUint(rxCPU, stderrBuf.String()),
		MemPicoKB:       extraerUint(rxMem, stderrBuf.String()),
		CtxVoluntary:    extraerUint(rxCtxVol, stderrBuf.String()),
		CtxInvoluntary:  extraerUint(rxCtxInv, stderrBuf.String()),
		PageFaultsMinor: extraerUint(rxPageFaults, stderrBuf.String()),
	}, nil
}

var (
	rxAlgo       = regexp.MustCompile(`Tiempo del algoritmo:\s+(\S+)`)
	rxUser       = regexp.MustCompile(`User time \(seconds\):\s*([0-9.]+)`)
	rxSys        = regexp.MustCompile(`System time \(seconds\):\s*([0-9.]+)`)
	rxCPU        = regexp.MustCompile(`Percent of CPU this job got:\s*(\d+)%`)
	rxMem        = regexp.MustCompile(`Maximum resident set size \(kbytes\):\s*(\d+)`)
	rxCtxVol     = regexp.MustCompile(`Voluntary context switches:\s*(\d+)`)
	rxCtxInv     = regexp.MustCompile(`Involuntary context switches:\s*(\d+)`)
	rxPageFaults = regexp.MustCompile(`Minor \(reclaiming a frame\) page faults:\s*(\d+)`)
)

func parseAlgoritmoTime(salida string) (time.Duration, error) {
	m := rxAlgo.FindStringSubmatch(salida)
	if len(m) < 2 {
		return 0, fmt.Errorf("'Tiempo del algoritmo:' no encontrado")
	}
	return time.ParseDuration(m[1])
}

func extraerFloat(re *regexp.Regexp, s string) float64 {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	return n
}

func extraerUint(re *regexp.Regexp, s string) uint64 {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.ParseUint(m[1], 10, 64)
	return n
}

type ResumenEstadistico struct {
	TiempoMin, TiempoMax              time.Duration
	TiempoMediana                     time.Duration
	TiempoMediaSimple                 time.Duration
	TiempoMediaTruncada               time.Duration
	TiempoDesvStd                     time.Duration
	MemPicoMin, MemPicoMax, MemPromKB uint64
	CPUPromedio                       float64
	CPUMin, CPUMax                    uint64
	UserTimeProm, SysTimeProm         float64
	CtxVolProm, CtxInvProm            float64
}

func calcularResumen(rs []ResultadoEjecucion) ResumenEstadistico {
	tiempos := make([]time.Duration, len(rs))
	var sumMem, sumCPU, sumUser, sumSys, sumCtxVol, sumCtxInv uint64
	var memMax, memMin uint64 = 0, ^uint64(0)
	var cpuMax, cpuMin uint64 = 0, ^uint64(0)
	var sumTiempo time.Duration
	for i, r := range rs {
		tiempos[i] = r.TiempoAlgoritmo
		sumTiempo += r.TiempoAlgoritmo
		sumMem += r.MemPicoKB
		sumCPU += r.CPUPercent
		sumUser += uint64(r.UserTime * 1000)
		sumSys += uint64(r.SysTime * 1000)
		sumCtxVol += r.CtxVoluntary
		sumCtxInv += r.CtxInvoluntary
		if r.MemPicoKB > memMax {
			memMax = r.MemPicoKB
		}
		if r.MemPicoKB > 0 && r.MemPicoKB < memMin {
			memMin = r.MemPicoKB
		}
		if r.CPUPercent > cpuMax {
			cpuMax = r.CPUPercent
		}
		if r.CPUPercent > 0 && r.CPUPercent < cpuMin {
			cpuMin = r.CPUPercent
		}
	}
	if memMin == ^uint64(0) {
		memMin = 0
	}
	if cpuMin == ^uint64(0) {
		cpuMin = 0
	}
	n := time.Duration(len(rs))

	sorted := append([]time.Duration{}, tiempos...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mediaSimple := sumTiempo / n
	return ResumenEstadistico{
		TiempoMin:           sorted[0],
		TiempoMax:           sorted[len(sorted)-1],
		TiempoMediana:       sorted[len(sorted)/2],
		TiempoMediaSimple:   mediaSimple,
		TiempoMediaTruncada: mediaTruncada(sorted, PORCENTAJE_TRUNCADO),
		TiempoDesvStd:       desvEstandar(tiempos, mediaSimple),
		MemPicoMin:          memMin,
		MemPicoMax:          memMax,
		MemPromKB:           sumMem / uint64(len(rs)),
		CPUPromedio:         float64(sumCPU) / float64(len(rs)),
		CPUMin:              cpuMin,
		CPUMax:              cpuMax,
		UserTimeProm:        float64(sumUser) / 1000.0 / float64(len(rs)),
		SysTimeProm:         float64(sumSys) / 1000.0 / float64(len(rs)),
		CtxVolProm:          float64(sumCtxVol) / float64(len(rs)),
		CtxInvProm:          float64(sumCtxInv) / float64(len(rs)),
	}
}

func mediaTruncada(sorted []time.Duration, porcentaje int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	descartar := len(sorted) * porcentaje / 100
	if descartar*2 >= len(sorted) {
		descartar = (len(sorted) - 1) / 2
	}
	inicio, fin := descartar, len(sorted)-descartar
	if fin <= inicio {
		return sorted[len(sorted)/2]
	}
	var total time.Duration
	for i := inicio; i < fin; i++ {
		total += sorted[i]
	}
	return total / time.Duration(fin-inicio)
}

func desvEstandar(durations []time.Duration, media time.Duration) time.Duration {
	if len(durations) < 2 {
		return 0
	}
	var sumSq float64
	for _, d := range durations {
		diff := float64(d - media)
		sumSq += diff * diff
	}
	return time.Duration(math.Sqrt(sumSq / float64(len(durations)-1)))
}

func GenerarReporte(r ResumenEstadistico, n int) string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString("================================================\n")
	b.WriteString("  REPORTE FINAL — MODO CONCURRENTE\n")
	b.WriteString("================================================\n\n")
	b.WriteString(fmt.Sprintf("Corridas exitosas: %d\n", n))
	if *flagWorkers > 0 {
		b.WriteString(fmt.Sprintf("Workers usados:    %d (forzado por flag)\n", *flagWorkers))
	} else {
		b.WriteString(fmt.Sprintf("Workers usados:    %d (default NumCPU)\n", runtime.NumCPU()))
	}
	b.WriteString("\n")
	b.WriteString("--- TIEMPO DEL ALGORITMO ---\n")
	b.WriteString(fmt.Sprintf("  Min:                 %s\n", formatD(r.TiempoMin)))
	b.WriteString(fmt.Sprintf("  Max:                 %s\n", formatD(r.TiempoMax)))
	b.WriteString(fmt.Sprintf("  Mediana:             %s\n", formatD(r.TiempoMediana)))
	b.WriteString(fmt.Sprintf("  Media simple:        %s\n", formatD(r.TiempoMediaSimple)))
	b.WriteString(fmt.Sprintf("  Media truncada 20%%:  %s    <- USAR ESTA PARA SPEEDUP\n", formatD(r.TiempoMediaTruncada)))
	b.WriteString(fmt.Sprintf("  Desv. estándar:      %s\n", formatD(r.TiempoDesvStd)))
	b.WriteString("\n--- USO DE CPU ---\n")
	b.WriteString(fmt.Sprintf("  Promedio:            %.0f%%   (>100%% indica multi-core efectivo)\n", r.CPUPromedio))
	b.WriteString(fmt.Sprintf("  Min / Max:           %d%% / %d%%\n", r.CPUMin, r.CPUMax))
	b.WriteString(fmt.Sprintf("  User time prom:      %.2fs\n", r.UserTimeProm))
	b.WriteString(fmt.Sprintf("  Sys  time prom:      %.2fs\n", r.SysTimeProm))
	b.WriteString("\n--- MEMORIA (RSS) ---\n")
	b.WriteString(fmt.Sprintf("  Min:                 %.0f MB\n", float64(r.MemPicoMin)/1024))
	b.WriteString(fmt.Sprintf("  Max:                 %.0f MB\n", float64(r.MemPicoMax)/1024))
	b.WriteString(fmt.Sprintf("  Promedio:            %.0f MB\n", float64(r.MemPromKB)/1024))
	b.WriteString("\n--- CONTEXT SWITCHES (scheduling overhead) ---\n")
	b.WriteString(fmt.Sprintf("  Voluntarios prom:    %.0f\n", r.CtxVolProm))
	b.WriteString(fmt.Sprintf("  Involuntarios prom:  %.0f\n", r.CtxInvProm))
	b.WriteString("\n")
	return b.String()
}

func formatD(d time.Duration) string {
	return fmt.Sprintf("%.3fs", d.Seconds())
}

func GuardarCSVCrudo(rs []ResultadoEjecucion, ruta string) error {
	if err := os.MkdirAll("benchmark", 0o755); err != nil {
		return err
	}
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{
		"num_ejecucion", "tiempo_algoritmo_s", "tiempo_wall_s",
		"user_time_s", "sys_time_s", "cpu_percent",
		"mem_pico_kb", "mem_pico_mb",
		"ctx_voluntary", "ctx_involuntary", "page_faults_minor",
	})
	for _, r := range rs {
		w.Write([]string{
			strconv.Itoa(r.NumEjecucion),
			fmt.Sprintf("%.4f", r.TiempoAlgoritmo.Seconds()),
			fmt.Sprintf("%.4f", r.TiempoWall.Seconds()),
			fmt.Sprintf("%.4f", r.UserTime),
			fmt.Sprintf("%.4f", r.SysTime),
			strconv.FormatUint(r.CPUPercent, 10),
			strconv.FormatUint(r.MemPicoKB, 10),
			fmt.Sprintf("%.2f", float64(r.MemPicoKB)/1024),
			strconv.FormatUint(r.CtxVoluntary, 10),
			strconv.FormatUint(r.CtxInvoluntary, 10),
			strconv.FormatUint(r.PageFaultsMinor, 10),
		})
	}
	w.Flush()
	return w.Error()
}

func GuardarCSVResumen(r ResumenEstadistico, n int, ruta string) error {
	if err := os.MkdirAll("benchmark", 0o755); err != nil {
		return err
	}
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"metrica", "valor"})
	w.Write([]string{"corridas", strconv.Itoa(n)})
	workers := runtime.NumCPU()
	if *flagWorkers > 0 {
		workers = *flagWorkers
	}
	w.Write([]string{"workers", strconv.Itoa(workers)})
	w.Write([]string{"tiempo_min_s", fmt.Sprintf("%.4f", r.TiempoMin.Seconds())})
	w.Write([]string{"tiempo_max_s", fmt.Sprintf("%.4f", r.TiempoMax.Seconds())})
	w.Write([]string{"tiempo_mediana_s", fmt.Sprintf("%.4f", r.TiempoMediana.Seconds())})
	w.Write([]string{"tiempo_media_simple_s", fmt.Sprintf("%.4f", r.TiempoMediaSimple.Seconds())})
	w.Write([]string{"tiempo_media_truncada_s", fmt.Sprintf("%.4f", r.TiempoMediaTruncada.Seconds())})
	w.Write([]string{"tiempo_desv_std_s", fmt.Sprintf("%.4f", r.TiempoDesvStd.Seconds())})
	w.Write([]string{"cpu_promedio_pct", fmt.Sprintf("%.2f", r.CPUPromedio)})
	w.Write([]string{"cpu_min_pct", strconv.FormatUint(r.CPUMin, 10)})
	w.Write([]string{"cpu_max_pct", strconv.FormatUint(r.CPUMax, 10)})
	w.Write([]string{"user_time_promedio_s", fmt.Sprintf("%.4f", r.UserTimeProm)})
	w.Write([]string{"sys_time_promedio_s", fmt.Sprintf("%.4f", r.SysTimeProm)})
	w.Write([]string{"mem_pico_min_mb", fmt.Sprintf("%.2f", float64(r.MemPicoMin)/1024)})
	w.Write([]string{"mem_pico_max_mb", fmt.Sprintf("%.2f", float64(r.MemPicoMax)/1024)})
	w.Write([]string{"mem_pico_promedio_mb", fmt.Sprintf("%.2f", float64(r.MemPromKB)/1024)})
	w.Write([]string{"ctx_voluntary_promedio", fmt.Sprintf("%.2f", r.CtxVolProm)})
	w.Write([]string{"ctx_involuntary_promedio", fmt.Sprintf("%.2f", r.CtxInvProm)})
	w.Flush()
	return w.Error()
}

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
