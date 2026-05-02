// Punto de entrada del modo SECUENCIAL del recomendador híbrido SEACE.
// Es la línea base monohilo contra la que el modo concurrente compite
// para calcular el speedup. Carga consolidado.csv FUERA del cronómetro
// y mide únicamente el algoritmo del paper Biswas (content-based +
// collaborative + fusión 60/40), sin E/S.
package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"seace/shared"
)

const rutaConsolidado = "../datos_procesados/consolidado.csv"

func main() {
	// Permitir ejecutar tanto desde go/ como desde go/secuencial/.
	ajustarCwd()

	log.Println("=== RECOMENDADOR SECUENCIAL ===")

	// 1. Lectura del CSV (FUERA del cronómetro: el benchmark mide algoritmo,
	//    no E/S, según indicación del profesor).
	log.Println("Leyendo consolidado.csv...")
	inicioLectura := time.Now()
	proveedores, convocatorias, err := LeerConsolidado(rutaConsolidado)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	log.Printf("Lectura: %d ordenes, %d convocatorias en %v",
		len(proveedores), len(convocatorias), time.Since(inicioLectura))

	// Mapa auxiliar RUC -> Razón Social (para el reporte Top10).
	nombresProv := make(map[string]string, len(proveedores)/30)
	for _, o := range proveedores {
		if _, ok := nombresProv[o.RUCProveedor]; !ok {
			nombresProv[o.RUCProveedor] = o.Proveedor
		}
	}

	// 2. Cronómetro del ALGORITMO (no incluye lectura).
	log.Println("=== INICIO DEL ALGORITMO (cronometrado) ===")
	inicioAlgo := time.Now()

	// 3. Modelo content-based (red N1 del paper Biswas).
	log.Println("Ejecutando content-based...")
	tCB := time.Now()
	perfiles := ConstruirPerfilesProveedores(proveedores)
	tokensConv := TokenizarConvocatorias(convocatorias)
	contentScores := CalcularContentScores(perfiles, tokensConv)
	log.Printf("content-based: %d perfiles, %d convocatorias unicas, %d scores en %v",
		len(perfiles), len(tokensConv), len(contentScores), time.Since(tCB))

	// 4. Modelo collaborative (red N3 del paper Biswas).
	log.Println("Ejecutando collaborative...")
	tCol := time.Now()
	matrizCollab := ConstruirMatrizCollab(proveedores)
	collabScores := CalcularCollabScores(matrizCollab, convocatorias)
	log.Printf("collaborative: matriz %d proveedores, %d scores en %v",
		len(matrizCollab), len(collabScores), time.Since(tCol))

	// 5. Fusión 60/40 (capa concatenate_2 del paper Biswas).
	log.Println("Ejecutando fusión...")
	tFu := time.Now()
	recomendaciones := FusionarScores(contentScores, collabScores)
	log.Printf("fusión: %d recomendaciones en %v", len(recomendaciones), time.Since(tFu))

	duracion := time.Since(inicioAlgo)

	// 6. Resumen.
	log.Println("=== RESULTADO ===")
	log.Printf("Content scores generados: %d", len(contentScores))
	log.Printf("Collab scores generados:  %d", len(collabScores))
	log.Printf("Recomendaciones finales:  %d", len(recomendaciones))
	log.Printf("Tiempo del algoritmo:     %v", duracion)
	log.Printf("Speedup vs concurrente:   PENDIENTE (correr concurrente/)")

	MostrarTop10(recomendaciones, nombresProv)
}

// LeerConsolidado abre el CSV unificado y reconstruye los structs
// shared.OrdenCompra y shared.Convocatoria según la columna fuente
// (12 columnas del esquema wide-table del preprocesamiento).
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

// MostrarTop10 ordena por ScoreFinal descendente y muestra una tabla
// con los 10 mejores matches (proveedor + convocatoria).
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

// ajustarCwd permite ejecutar tanto desde go/ como desde go/secuencial/
// sin reventar las rutas relativas (../datos_procesados/...).
func ajustarCwd() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	if filepath.Base(cwd) == "secuencial" {
		return
	}
	if _, err := os.Stat("secuencial"); err == nil {
		_ = os.Chdir("secuencial")
		return
	}
	if _, err := os.Stat("go/secuencial"); err == nil {
		_ = os.Chdir("go/secuencial")
	}
}
