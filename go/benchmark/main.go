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
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	NUM_EJECUCIONES_DEFAULT = 11
	PORCENTAJE_TRUNCADO     = 20
	RUTA_BIN_SEQ            = "../bin/secuencial"
	RUTA_BIN_CONC           = "../bin/concurrente"
	RUTA_CSV_REPORTE        = "benchmark_resultados.csv"
)

var (
	flagN          = flag.Int("n", NUM_EJECUCIONES_DEFAULT, "ejecuciones por modo")
	flagSinCompile = flag.Bool("nocompile", false, "no recompilar los binarios")
	flagSinWarmup  = flag.Bool("nowarmup", false, "saltar la ejecución de calentamiento de caché")
)

// Dato de una sola corrida.
type ResultadoEjecucion struct {
	Modo         string
	NumEjecucion int
	Tiempo       time.Duration
	Memoria      uint64 // bytes
	NumWorkers   int
}

// Estadísticas sobre N ejecuciones de un modo.
type ResumenBenchmark struct {
	Modo           string
	Ejecuciones    []ResultadoEjecucion
	MediaSimple    time.Duration
	MediaTruncada  time.Duration
	Mediana        time.Duration
	DesviacionStd  time.Duration
	Min, Max       time.Duration
	MemoriaPicoMax uint64
}

func main() {
	flag.Parse()
	log.Println("=== BENCHMARK SECUENCIAL VS CONCURRENTE ===")
	log.Printf("Ejecuciones por modo: %d", *flagN)
	log.Printf("Truncado: %d%% top + %d%% bottom", PORCENTAJE_TRUNCADO, PORCENTAJE_TRUNCADO)
	log.Printf("CPUs detectadas: %d", runtime.NumCPU())

	ajustarCwd()

	// Compilar los binarios si no se pidió lo contrario, y verificar que existan.
	if !*flagSinCompile {
		log.Println("Compilando binarios secuencial y concurrente...")
		if err := compilarBinarios(); err != nil {
			log.Fatalf("Error compilando: %v", err)
		}
	}
	if _, err := os.Stat(RUTA_BIN_SEQ); err != nil {
		log.Fatalf("Binario no encontrado: %s — corre sin --nocompile primero", RUTA_BIN_SEQ)
	}
	if _, err := os.Stat(RUTA_BIN_CONC); err != nil {
		log.Fatalf("Binario no encontrado: %s — corre sin --nocompile primero", RUTA_BIN_CONC)
	}

	// Calentar la caché del SO para evitar que la primera corrida de cada modo sea un outlier por falta de caché.
	if !*flagSinWarmup {
		log.Println("Calentando caché del SO (1 corrida descartada de cada modo)...")
		if _, _, err := EjecutarBinario(RUTA_BIN_SEQ); err != nil {
			log.Printf("[WARN] warmup secuencial: %v", err)
		}
		if _, _, err := EjecutarBinario(RUTA_BIN_CONC); err != nil {
			log.Printf("[WARN] warmup concurrente: %v", err)
		}
	}

	// Resultados 
	log.Println("--- SECUENCIAL ---")
	resSeq := ejecutarLoop("secuencial", RUTA_BIN_SEQ, *flagN, 1)
	log.Println("--- CONCURRENTE ---")
	resConc := ejecutarLoop("concurrente", RUTA_BIN_CONC, *flagN, runtime.NumCPU())

	// Reporte
	seqResumen := calcularResumen("secuencial", resSeq)
	concResumen := calcularResumen("concurrente", resConc)
	fmt.Println(GenerarReporte(seqResumen, concResumen))

	// Guardar csv
	todos := append([]ResultadoEjecucion{}, resSeq...)
	todos = append(todos, resConc...)
	if err := GuardarCSV(todos, RUTA_CSV_REPORTE); err != nil {
		log.Printf("[WARN] error guardando CSV: %v", err)
	} else {
		log.Printf("CSV con datos crudos: %s", RUTA_CSV_REPORTE)
	}
}

func ejecutarLoop(modo, ruta string, n, workers int) []ResultadoEjecucion {
	res := make([]ResultadoEjecucion, 0, n)
	for i := 1; i <= n; i++ {
		log.Printf("%s %d/%d...", modo, i, n)
		t0 := time.Now()
		d, mem, err := EjecutarBinario(ruta)
		wall := time.Since(t0)
		if err != nil {
			log.Printf("[ERROR] %s %d falló (wall %v): %v", modo, i, wall, err)
			continue
		}
		log.Printf("  -> algoritmo=%v  wall=%v  mem=%s", d, wall, formatMem(mem))
		res = append(res, ResultadoEjecucion{
			Modo:         modo,
			NumEjecucion: i,
			Tiempo:       d,
			Memoria:      mem,
			NumWorkers:   workers,
		})
	}
	return res
}

func EjecutarBinario(ruta string) (time.Duration, uint64, error) {
	var stdoutBuf, stderrBuf bytes.Buffer
	var cmd *exec.Cmd
	if _, err := os.Stat("/usr/bin/time"); err == nil {
		cmd = exec.Command("/usr/bin/time", "-v", ruta)
	} else {
		cmd = exec.Command(ruta)
	}
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		return 0, 0, fmt.Errorf("ejecutando %s: %w", ruta, err)
	}
	salida := stdoutBuf.String() + stderrBuf.String()
	duracion, err := parseAlgoritmoTime(salida)
	if err != nil {
		return 0, 0, fmt.Errorf("parseando tiempo: %w", err)
	}
	memoria := parseMemoriaTime(stderrBuf.String())
	return duracion, memoria, nil
}

var rxAlgo = regexp.MustCompile(`Tiempo del algoritmo:\s+(\S+)`)

func parseAlgoritmoTime(salida string) (time.Duration, error) {
	matches := rxAlgo.FindStringSubmatch(salida)
	if len(matches) < 2 {
		return 0, fmt.Errorf("'Tiempo del algoritmo:' no encontrado en la salida del binario")
	}
	return time.ParseDuration(matches[1])
}

var rxMem = regexp.MustCompile(`Maximum resident set size \(kbytes\):\s*(\d+)`)

func parseMemoriaTime(s string) uint64 {
	matches := rxMem.FindStringSubmatch(s)
	if len(matches) < 2 {
		return 0
	}
	n, _ := strconv.ParseUint(matches[1], 10, 64)
	return n * 1024
}

func compilarBinarios() error {
	goBin := encontrarGo()
	if goBin == "" {
		return fmt.Errorf("ejecutable de Go no encontrado en PATH ni en /usr/local/go/bin/go")
	}
	if err := os.MkdirAll("../bin", 0o755); err != nil {
		return err
	}
	cmds := [][]string{
		{goBin, "build", "-o", "../bin/secuencial", "../secuencial"},
		{goBin, "build", "-o", "../bin/concurrente", "../concurrente"},
	}
	for _, c := range cmds {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("compilando %s: %w", c[3], err)
		}
	}
	return nil
}

func encontrarGo() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	if _, err := os.Stat("/usr/local/go/bin/go"); err == nil {
		return "/usr/local/go/bin/go"
	}
	return ""
}

func calcularResumen(modo string, ejs []ResultadoEjecucion) ResumenBenchmark {
	if len(ejs) == 0 {
		return ResumenBenchmark{Modo: modo}
	}
	ds := make([]time.Duration, len(ejs))
	var memMax uint64
	for i, e := range ejs {
		ds[i] = e.Tiempo
		if e.Memoria > memMax {
			memMax = e.Memoria
		}
	}
	sorted := append([]time.Duration{}, ds...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var sum time.Duration
	for _, d := range ds {
		sum += d
	}
	media := sum / time.Duration(len(ds))

	return ResumenBenchmark{
		Modo:           modo,
		Ejecuciones:    ejs,
		MediaSimple:    media,
		MediaTruncada:  CalcularMediaTruncada(ds, PORCENTAJE_TRUNCADO),
		Mediana:        sorted[len(sorted)/2],
		DesviacionStd:  CalcularDesviacionStd(ds, media),
		Min:            sorted[0],
		Max:            sorted[len(sorted)-1],
		MemoriaPicoMax: memMax,
	}
}

func CalcularMediaTruncada(durations []time.Duration, porcentaje int) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	sorted := append([]time.Duration{}, durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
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


func CalcularDesviacionStd(durations []time.Duration, media time.Duration) time.Duration {
	if len(durations) < 2 {
		return 0
	}
	var sumSq float64
	for _, d := range durations {
		diff := float64(d - media)
		sumSq += diff * diff
	}
	variance := sumSq / float64(len(durations)-1)
	return time.Duration(math.Sqrt(variance))
}


func GenerarReporte(seq, conc ResumenBenchmark) string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString("COMPARATIVA SECUENCIAL VS CONCURRENTE\n")
	b.WriteString("======================================\n\n")
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Métrica", "Secuencial", "Concurrente"))
	b.WriteString(strings.Repeat("-", 53) + "\n")
	b.WriteString(fmt.Sprintf("%-22s %14d %14d\n", "Ejecuciones", len(seq.Ejecuciones), len(conc.Ejecuciones)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Min", formatD(seq.Min), formatD(conc.Min)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Max", formatD(seq.Max), formatD(conc.Max)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Mediana", formatD(seq.Mediana), formatD(conc.Mediana)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Media simple", formatD(seq.MediaSimple), formatD(conc.MediaSimple)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s  <- USAR ESTA\n", "Media truncada", formatD(seq.MediaTruncada), formatD(conc.MediaTruncada)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Desv. estandar", formatD(seq.DesviacionStd), formatD(conc.DesviacionStd)))
	b.WriteString(fmt.Sprintf("%-22s %14s %14s\n", "Memoria pico", formatMem(seq.MemoriaPicoMax), formatMem(conc.MemoriaPicoMax)))
	b.WriteString("\n")

	if conc.MediaTruncada == 0 || seq.MediaTruncada == 0 {
		b.WriteString("(no se puede calcular speedup: tiempos en cero o ejecuciones fallidas)\n")
		return b.String()
	}
	speedup := seq.MediaTruncada.Seconds() / conc.MediaTruncada.Seconds()
	b.WriteString(fmt.Sprintf("SPEEDUP (media truncada): %.2fx\n", speedup))
	n := runtime.NumCPU()
	b.WriteString(fmt.Sprintf("EFICIENCIA paralela:   %.2f / %d hilos = %.1f%%\n",
		speedup, n, speedup/float64(n)*100))
	if n >= 2 {
		fisicos := n / 2
		b.WriteString(fmt.Sprintf("                       %.2f / %d cores fisicos (estim. con HT) = %.1f%%\n",
			speedup, fisicos, speedup/float64(fisicos)*100))
	}
	b.WriteString(fmt.Sprintf("\nWorkers concurrente: %d (runtime.NumCPU)\n", n))
	return b.String()
}

func formatD(d time.Duration) string {
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func formatMem(b uint64) string {
	if b == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.0f MB", float64(b)/1024/1024)
}

func GuardarCSV(resultados []ResultadoEjecucion, ruta string) error {
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = ';'
	if err := w.Write([]string{"modo", "num_ejecucion", "tiempo_segundos", "memoria_mb", "num_workers"}); err != nil {
		return err
	}
	for _, r := range resultados {
		if err := w.Write([]string{
			r.Modo,
			strconv.Itoa(r.NumEjecucion),
			fmt.Sprintf("%.4f", r.Tiempo.Seconds()),
			fmt.Sprintf("%.1f", float64(r.Memoria)/1024/1024),
			strconv.Itoa(r.NumWorkers),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func ajustarCwd() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	if filepath.Base(cwd) == "benchmark" {
		return
	}
	if _, err := os.Stat("benchmark"); err == nil {
		_ = os.Chdir("benchmark")
		return
	}
	if _, err := os.Stat("go/benchmark"); err == nil {
		_ = os.Chdir("go/benchmark")
	}
}
