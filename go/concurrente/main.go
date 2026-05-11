// Punto de entrada del modo CONCURRENTE del recomendador híbrido SEACE.
// Espejo Go del modelo Promela en simulacion.pml: lanza un goroutine para
// content-based (con Worker Pool interno) y otro para collaborative que
// corren en paralelo, los sincroniza con sync.WaitGroup, y delega la fusión
// 60/40 a un módulo que protege el map compartido con sync.Mutex (regla de
// oro: 1 goroutine a la vez en la zona crítica).
//
// Mide el tiempo SOLO del algoritmo (lectura del CSV queda fuera del
// cronómetro). El speedup es T_secuencial / T_concurrente con el mismo
// dataset y el mismo nivel de optimización en el inner loop.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"seace/shared"
)

const (
	rutaConsolidado    = "../datos_procesados/consolidado.csv"
	tiempoSecuencial_s = 75.05 // baseline medido localmente para reportar speedup
)

// numWorkers controla el tamaño del Worker Pool de CalcularContentScoresConcurrente.
// Configurable con el flag -workers.
//
// Default = 24, valor empírico óptimo identificado en el análisis del
// punto de inflexión (benchmark/punto_inflexion): 7.96× speedup, vs 7.32×
// con NumCPU=16. La sobre-asignación moderada (24 workers sobre 16 hilos
// lógicos) oculta latencias de scheduling y cache misses.
const workersOptimo = 24

var numWorkers int

func main() {
	flag.IntVar(&numWorkers, "workers", workersOptimo,
		"número de workers del Worker Pool (default: 24, óptimo medido)")
	flag.Parse()

	ajustarCwd()

	log.Println("=== RECOMENDADOR CONCURRENTE ===")
	log.Printf("Workers: %d (de %d CPUs disponibles)", numWorkers, runtime.NumCPU())

	// 1. Lectura FUERA del cronómetro.
	log.Println("Leyendo consolidado.csv...")
	inicioLectura := time.Now()
	proveedores, convocatorias, err := LeerConsolidado(rutaConsolidado)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	log.Printf("Lectura: %d ordenes, %d convocatorias en %v",
		len(proveedores), len(convocatorias), time.Since(inicioLectura))

	nombresProv := make(map[string]string, len(proveedores)/30)
	for _, o := range proveedores {
		if _, ok := nombresProv[o.RUCProveedor]; !ok {
			nombresProv[o.RUCProveedor] = o.Proveedor
		}
	}

	// 2. Cronómetro del algoritmo.
	log.Println("=== INICIO DEL ALGORITMO (cronometrado) ===")
	inicioAlgo := time.Now()

	// 3. Preparación de datos: secuencial inevitablemente, son las
	//    estructuras compartidas que los workers van a leer (read-only).
	tPrep := time.Now()
	perfiles := ConstruirPerfilesProveedores(proveedores)
	tokensConv := TokenizarConvocatorias(convocatorias)
	matrizCollab := ConstruirMatrizCollab(proveedores)
	log.Printf("preparación: %d perfiles, %d convs únicas, matriz %d en %v",
		len(perfiles), len(tokensConv), len(matrizCollab), time.Since(tPrep))

	// 4. Fan-out: content-based y collaborative en paralelo.
	//    Espejo de los procesos ContentWorker y CollabWorker en simulacion.pml.
	var contentScores []shared.ScoreContent
	var collabScores []shared.ScoreCollab
	var wg sync.WaitGroup
	wg.Add(2)

	tFan := time.Now()
	go func() {
		defer wg.Done()
		t := time.Now()
		contentScores = CalcularContentScoresConcurrente(perfiles, tokensConv, numWorkers)
		log.Printf("[ContentWorker] %d scores en %v", len(contentScores), time.Since(t))
	}()
	go func() {
		defer wg.Done()
		t := time.Now()
		collabScores = CalcularCollabScores(matrizCollab, convocatorias)
		log.Printf("[CollabWorker]  %d scores en %v", len(collabScores), time.Since(t))
	}()
	wg.Wait()
	log.Printf("fan-out content+collab: %v", time.Since(tFan))

	// 5. Fusión 60/40 con sync.Mutex (regla de oro).
	tFu := time.Now()
	recomendaciones := FusionarScores(contentScores, collabScores)
	log.Printf("fusión (con mutex): %d recomendaciones en %v",
		len(recomendaciones), time.Since(tFu))

	duracion := time.Since(inicioAlgo)

	// 6. Resumen + speedup.
	log.Println("=== RESULTADO ===")
	log.Printf("Content scores generados: %d", len(contentScores))
	log.Printf("Collab scores generados:  %d", len(collabScores))
	log.Printf("Recomendaciones finales:  %d", len(recomendaciones))
	log.Printf("Tiempo del algoritmo:     %v", duracion)
	log.Printf("Speedup vs secuencial (%.2fs): %.2fx",
		tiempoSecuencial_s, tiempoSecuencial_s/duracion.Seconds())

	MostrarTop10(recomendaciones, nombresProv)
}

// LeerConsolidado abre el CSV unificado y reconstruye los structs.
// Idéntica a la versión secuencial: la lectura no participa del benchmark.
func LeerConsolidado(ruta string) ([]shared.OrdenCompra, []shared.Convocatoria, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return nil, nil, fmt.Errorf("abriendo %s: %w", ruta, err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.Comma = ';'
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	if _, err := reader.Read(); err != nil {
		return nil, nil, fmt.Errorf("leyendo headers: %w", err)
	}

	ordenes := make([]shared.OrdenCompra, 0, 1_200_000)
	convs := make([]shared.Convocatoria, 0, 150_000)
	descartadas := 0

	for {
		fila, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			descartadas++
			continue
		}
		if len(fila) < 12 {
			descartadas++
			continue
		}
		switch fila[0] {
		case "PERU_COMPRAS":
			total, _ := strconv.ParseFloat(fila[8], 64)
			fecha, _ := time.Parse("2006-01-02 15:04:05", fila[9])
			ordenes = append(ordenes, shared.OrdenCompra{
				OrdenElectronica:   fila[1],
				RUCProveedor:       fila[2],
				Proveedor:          fila[3],
				RUCEntidad:         fila[4],
				Entidad:            fila[5],
				AcuerdoMarco:       fila[6],
				Total:              total,
				FechaFormalizacion: fecha,
				Estado:             fila[11],
			})
		case "OSCE":
			monto, _ := strconv.ParseFloat(fila[8], 64)
			fecha, _ := time.Parse("2006-01-02 15:04:05", fila[9])
			convs = append(convs, shared.Convocatoria{
				CodigoConvocatoria: fila[1],
				EntidadRUC:         fila[4],
				Entidad:            fila[5],
				DescripcionItem:    fila[7],
				MontoReferencial:   monto,
				FechaConvocatoria:  fecha,
				Departamento:       fila[10],
				ObjetoContractual:  fila[11],
			})
		}
	}
	if descartadas > 0 {
		log.Printf("[WARN] LeerConsolidado: %d filas descartadas", descartadas)
	}
	return ordenes, convs, nil
}

// MostrarTop10 — idéntica a la del secuencial; permite verificar que las
// recomendaciones top coincidan entre ambas versiones (correctness).
func MostrarTop10(recs []shared.Recomendacion, nombres map[string]string) {
	if len(recs) == 0 {
		log.Println("(no hay recomendaciones para mostrar)")
		return
	}
	sort.Slice(recs, func(i, j int) bool {
		return recs[i].ScoreFinal > recs[j].ScoreFinal
	})
	n := 10
	if len(recs) < n {
		n = len(recs)
	}
	fmt.Println()
	fmt.Println("=== TOP 10 RECOMENDACIONES ===")
	fmt.Printf("%-13s | %-40s | %-22s | %7s | %7s | %7s\n",
		"RUC", "PROVEEDOR", "CONVOCATORIA", "CONTENT", "COLLAB", "FINAL")
	fmt.Println(strings.Repeat("-", 110))
	for i := 0; i < n; i++ {
		r := recs[i]
		nombre := nombres[r.RUCProveedor]
		if len(nombre) > 40 {
			nombre = nombre[:37] + "..."
		}
		fmt.Printf("%-13s | %-40s | %-22s | %7.4f | %7.4f | %7.4f\n",
			r.RUCProveedor, nombre, r.CodigoConvocatoria,
			r.ScoreContent, r.ScoreCollab, r.ScoreFinal)
	}
}

func ajustarCwd() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	if filepath.Base(cwd) == "concurrente" {
		return
	}
	if _, err := os.Stat("concurrente"); err == nil {
		_ = os.Chdir("concurrente")
		return
	}
	if _, err := os.Stat("go/concurrente"); err == nil {
		_ = os.Chdir("go/concurrente")
	}
}
