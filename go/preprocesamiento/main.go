// Punto de entrada del PREPROCESAMIENTO: orquesta lectura → limpieza →
// replicación → escritura del CSV consolidado. Se ejecuta UNA SOLA VEZ
// antes del benchmark. NO forma parte de la comparación secuencial vs
// concurrente: el profesor pidió simular el algoritmo del recomendador,
// no la preparación de los datos.
//
// Salida: ../datos_procesados/consolidado.csv con esquema unificado de
// 12 columnas (wide-table) que combina PERÚ COMPRAS y OSCE.
package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"seace/shared"
)

const (
	rutaSalida    = "../datos_procesados/consolidado.csv"
	objetivoFilas = 1_000_000
)

func main() {
	inicio := time.Now()

	// Las rutas relativas de lectura.go (../../dataset/...) asumen que el
	// cwd es go/preprocesamiento/. Esto ajusta el cwd para que funcione
	// también cuando el usuario invoca `go run ./preprocesamiento/` desde go/.
	ajustarCwd()

	log.Println("=== PREPROCESAMIENTO SEACE ===")
	log.Println("Iniciando lectura de datasets...")

	// 1. Lectura
	ordenes, err := LeerOrdenesCompra()
	if err != nil {
		log.Fatalf("Error leyendo PERU COMPRAS: %v", err)
	}
	convocatorias, err := LeerConvocatorias()
	if err != nil {
		log.Fatalf("Error leyendo OSCE: %v", err)
	}

	// 2. Limpieza
	log.Println("=== LIMPIEZA ===")
	ordenesLimpias, statsPeru := LimpiarOrdenes(ordenes)
	ResumenLimpieza(statsPeru, "PERU COMPRAS")
	convocatoriasLimpias, statsOSCE := LimpiarConvocatorias(convocatorias)
	ResumenLimpieza(statsOSCE, "OSCE")

	// 3. Calcular factor de replicación sobre la SUMA de ambas fuentes,
	//    para preservar la proporción original entre ellas.
	totalActual := len(ordenesLimpias) + len(convocatoriasLimpias)
	factor := CalcularFactor(totalActual, objetivoFilas)
	log.Printf("=== REPLICACIÓN (factor %dx) ===", factor)

	// 4. Replicación
	ordenesFinal := ReplicarOrdenes(ordenesLimpias, factor)
	convocatoriasFinal := ReplicarConvocatorias(convocatoriasLimpias, factor)
	ResumenReplicacion(len(ordenesLimpias), len(convocatoriasLimpias), factor)

	// 5. Escritura del CSV consolidado
	log.Println("=== ESCRIBIENDO CSV CONSOLIDADO ===")
	if err := EscribirConsolidado(ordenesFinal, convocatoriasFinal, rutaSalida); err != nil {
		log.Fatalf("Error escribiendo consolidado: %v", err)
	}

	// 6. Resumen final
	duracion := time.Since(inicio)
	total := len(ordenesFinal) + len(convocatoriasFinal)
	log.Println("=== COMPLETADO ===")
	log.Printf("Total registros generados: %s", formatearNumero(total))
	log.Printf("Archivo: %s", rutaSalida)
	log.Printf("Tiempo total: %v", duracion)
	if duracion.Seconds() > 0 {
		log.Printf("Velocidad: %.0f registros/segundo",
			float64(total)/duracion.Seconds())
	}
}

// ajustarCwd lleva el directorio de trabajo a go/preprocesamiento/ si el
// usuario invocó el binario desde go/ (caso típico de `go run ./preprocesamiento/`).
// Si ya estamos dentro de preprocesamiento/, no hace nada.
func ajustarCwd() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	if filepath.Base(cwd) == "preprocesamiento" {
		return
	}
	if _, err := os.Stat("preprocesamiento"); err == nil {
		if err := os.Chdir("preprocesamiento"); err != nil {
			log.Fatalf("no se pudo cambiar a preprocesamiento/: %v", err)
		}
		return
	}
	if _, err := os.Stat("go/preprocesamiento"); err == nil {
		_ = os.Chdir("go/preprocesamiento")
	}
}

// EscribirConsolidado vuelca todas las órdenes y convocatorias en un único
// CSV con esquema unificado de 12 columnas (separador ';', UTF-8). Crea la
// carpeta destino si no existe. El CSV resultante alimenta directamente al
// recomendador (secuencial y concurrente).
func EscribirConsolidado(ordenes []shared.OrdenCompra, convocatorias []shared.Convocatoria, ruta string) error {
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return fmt.Errorf("creando directorio %s: %w", filepath.Dir(ruta), err)
	}
	f, err := os.Create(ruta)
	if err != nil {
		return fmt.Errorf("creando archivo %s: %w", ruta, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	w.Comma = ';'

	headers := []string{
		"fuente", "clave_unica", "ruc_proveedor", "proveedor",
		"ruc_entidad", "entidad", "categoria", "descripcion",
		"monto", "fecha", "departamento", "estado_o_objeto",
	}
	if err := w.Write(headers); err != nil {
		return fmt.Errorf("escribiendo headers: %w", err)
	}

	escritas := 0
	for _, o := range ordenes {
		if err := w.Write(filaDesdeOrden(o)); err != nil {
			return fmt.Errorf("escribiendo orden %s: %w", o.OrdenElectronica, err)
		}
		escritas++
		if escritas%100_000 == 0 {
			log.Printf("[INFO] EscribirConsolidado: %s filas escritas", formatearNumero(escritas))
		}
	}
	for _, c := range convocatorias {
		if err := w.Write(filaDesdeConvocatoria(c)); err != nil {
			return fmt.Errorf("escribiendo convocatoria %s: %w", c.CodigoConvocatoria, err)
		}
		escritas++
		if escritas%100_000 == 0 {
			log.Printf("[INFO] EscribirConsolidado: %s filas escritas", formatearNumero(escritas))
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}
	log.Printf("[INFO] EscribirConsolidado: total %s filas + 1 header",
		formatearNumero(escritas))
	return nil
}

// filaDesdeOrden mapea una OrdenCompra al esquema unificado de 12 columnas.
// Los campos que no aplican a PERÚ COMPRAS (descripcion, departamento)
// quedan vacíos.
func filaDesdeOrden(o shared.OrdenCompra) []string {
	fechaStr := ""
	if !o.FechaFormalizacion.IsZero() {
		fechaStr = o.FechaFormalizacion.Format("2006-01-02 15:04:05")
	}
	return []string{
		"PERU_COMPRAS",
		o.OrdenElectronica,
		o.RUCProveedor,
		o.Proveedor,
		o.RUCEntidad,
		o.Entidad,
		o.AcuerdoMarco,
		"", // PERU COMPRAS no tiene texto libre
		strconv.FormatFloat(o.Total, 'f', 2, 64),
		fechaStr,
		"", // sin departamento
		o.Estado,
	}
}

// filaDesdeConvocatoria mapea una Convocatoria al esquema unificado.
// Los campos que no aplican a OSCE (ruc_proveedor, proveedor, categoria)
// quedan vacíos. Para descripcion se prefiere DescripcionItem; si está
// vacío se cae a DescripcionProceso.
func filaDesdeConvocatoria(c shared.Convocatoria) []string {
	fechaStr := ""
	if !c.FechaConvocatoria.IsZero() {
		fechaStr = c.FechaConvocatoria.Format("2006-01-02 15:04:05")
	}
	descripcion := strings.TrimSpace(c.DescripcionItem)
	if descripcion == "" {
		descripcion = strings.TrimSpace(c.DescripcionProceso)
	}
	return []string{
		"OSCE",
		c.CodigoConvocatoria,
		"", // OSCE no tiene RUC del proveedor (la convocatoria aún no se adjudica)
		"", // sin proveedor
		c.EntidadRUC,
		c.Entidad,
		"", // OSCE no usa ACUERDO_MARCO
		descripcion,
		strconv.FormatFloat(c.MontoReferencial, 'f', 2, 64),
		fechaStr,
		c.Departamento,
		c.ObjetoContractual,
	}
}
