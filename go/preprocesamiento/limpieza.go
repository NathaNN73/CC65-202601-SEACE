// Limpieza del PREPROCESAMIENTO: filtra ruido y normaliza campos en los
// slices que entrega lectura.go. Aplica los filtros baratos primero
// (estado, monto, vacíos) y la deduplicación al final, en una única pasada
// por slice. Sigue siendo monohilo: la concurrencia llega después en el
// recomendador, no aquí.
package main

import (
	"fmt"
	"log"
	"strings"

	"seace/shared"
)

// EstadisticasLimpieza acumula los conteos de descarte por categoría para
// el reporte final. Los filtros son mutuamente excluyentes: una fila
// descartada se contabiliza únicamente en la primera categoría que falla.
type EstadisticasLimpieza struct {
	Iniciales             int
	Finales               int
	DescartadasEstado     int
	DescartadasMonto      int
	DescartadasVacias     int
	DescartadasDuplicadas int
}

// Umbrales de monto en soles. Los outliers >50M son típicamente errores de
// digitación: ningún ítem de catálogo electrónico llega a esa escala. Los
// montos ≤0 son regalos o filas de ajuste contable, también descartables.
const (
	montoMin = 0.0
	montoMax = 50_000_000.0
)

// LimpiarOrdenes filtra y normaliza las órdenes de PERÚ COMPRAS en una sola
// pasada. Devuelve el slice limpio y las estadísticas de descarte.
//
// Orden de aplicación (de más barato a más caro):
//
//	(a) Estado != ACEPTADA               → DescartadasEstado
//	(b) Total fuera de rango             → DescartadasMonto
//	(c) RUCProveedor/AcuerdoMarco vacíos → DescartadasVacias
//	(d) Normalización ToUpper sobre los sobrevivientes
//	(e) Dedup por OrdenElectronica       → DescartadasDuplicadas
func LimpiarOrdenes(ordenes []shared.OrdenCompra) ([]shared.OrdenCompra, EstadisticasLimpieza) {
	stats := EstadisticasLimpieza{Iniciales: len(ordenes)}
	salida := make([]shared.OrdenCompra, 0, len(ordenes))
	vistos := make(map[string]bool, len(ordenes))

	for _, o := range ordenes {
		// (a) Filtro estado: solo ACEPTADA representa una transacción real.
		if strings.ToUpper(strings.TrimSpace(o.Estado)) != "ACEPTADA" {
			stats.DescartadasEstado++
			continue
		}
		// (b) Filtro monto: ≤0 (regalo/error) o >50M (outlier).
		if o.Total <= montoMin || o.Total > montoMax {
			stats.DescartadasMonto++
			continue
		}
		// (c) Filtro vacíos: sin proveedor o sin categoría no hay entrada
		//     útil para el modelo collaborative.
		if strings.TrimSpace(o.RUCProveedor) == "" || strings.TrimSpace(o.AcuerdoMarco) == "" {
			stats.DescartadasVacias++
			continue
		}
		// (d) Normalización a mayúsculas en los campos que se van a agrupar
		//     o filtrar más adelante (ahorra colisiones por capitalización).
		o.AcuerdoMarco = strings.ToUpper(strings.TrimSpace(o.AcuerdoMarco))
		o.Estado = strings.ToUpper(strings.TrimSpace(o.Estado))
		// (e) Dedup por OrdenElectronica. Si la clave está vacía dejamos
		//     pasar la fila (no podemos identificar si es repetida).
		if o.OrdenElectronica != "" {
			if vistos[o.OrdenElectronica] {
				stats.DescartadasDuplicadas++
				continue
			}
			vistos[o.OrdenElectronica] = true
		}
		salida = append(salida, o)
	}
	stats.Finales = len(salida)
	if stats.Finales == 0 && stats.Iniciales > 0 {
		log.Printf("[WARN] LimpiarOrdenes: todas las órdenes fueron descartadas (entrada=%d)", stats.Iniciales)
	}
	return salida, stats
}

// LimpiarConvocatorias filtra y normaliza las convocatorias del OSCE en una
// sola pasada. OSCE no tiene un campo "estado" análogo al de PERÚ COMPRAS,
// por eso el filtro (a) aquí valida que exista al menos una descripción
// (sin texto no hay insumo para el modelo content-based).
//
// Como EstadisticasLimpieza solo tiene una categoría "Vacias", se acumulan
// ahí tanto las filas sin descripción como las que tienen CodigoConvocatoria
// o EntidadRUC vacíos. DescartadasEstado queda siempre en 0 para OSCE.
func LimpiarConvocatorias(convocatorias []shared.Convocatoria) ([]shared.Convocatoria, EstadisticasLimpieza) {
	stats := EstadisticasLimpieza{Iniciales: len(convocatorias)}
	salida := make([]shared.Convocatoria, 0, len(convocatorias))
	vistos := make(map[string]bool, len(convocatorias))

	for _, c := range convocatorias {
		// (a) Filtro descripción: si AMBAS están vacías no hay texto que
		//     tokenizar; si solo una está vacía conservamos la fila.
		desProc := strings.TrimSpace(c.DescripcionProceso)
		desItem := strings.TrimSpace(c.DescripcionItem)
		if desProc == "" && desItem == "" {
			stats.DescartadasVacias++
			continue
		}
		// (b) Filtro monto.
		if c.MontoReferencial <= montoMin || c.MontoReferencial > montoMax {
			stats.DescartadasMonto++
			continue
		}
		// (c) Filtro campos críticos.
		if strings.TrimSpace(c.CodigoConvocatoria) == "" || strings.TrimSpace(c.EntidadRUC) == "" {
			stats.DescartadasVacias++
			continue
		}
		// (d) Normalización a mayúsculas en los categóricos (mejora el
		//     agrupamiento por sector / departamento / objeto contractual).
		c.ObjetoContractual = strings.ToUpper(strings.TrimSpace(c.ObjetoContractual))
		c.TipoEntidad = strings.ToUpper(strings.TrimSpace(c.TipoEntidad))
		c.Sector = strings.ToUpper(strings.TrimSpace(c.Sector))
		c.Departamento = strings.ToUpper(strings.TrimSpace(c.Departamento))
		// (e) Dedup por CodigoConvocatoria.
		if vistos[c.CodigoConvocatoria] {
			stats.DescartadasDuplicadas++
			continue
		}
		vistos[c.CodigoConvocatoria] = true
		salida = append(salida, c)
	}
	stats.Finales = len(salida)
	if stats.Finales == 0 && stats.Iniciales > 0 {
		log.Printf("[WARN] LimpiarConvocatorias: todas las convocatorias fueron descartadas (entrada=%d)", stats.Iniciales)
	}
	return salida, stats
}

// ResumenLimpieza imprime el reporte por fuente con los conteos por
// categoría y el porcentaje de retención respecto al total de entrada.
// Reutiliza formatearNumero (definido en lectura.go) para que las cifras
// salgan con coma como separador de miles.
func ResumenLimpieza(stats EstadisticasLimpieza, etiqueta string) {
	fmt.Println()
	fmt.Printf("=== Limpieza: %s ===\n", etiqueta)
	fmt.Printf("%-25s%9s\n", "Entrada:", formatearNumero(stats.Iniciales))
	fmt.Printf("%-25s%9s\n", "Descartadas por estado:", formatearNumero(stats.DescartadasEstado))
	fmt.Printf("%-25s%9s\n", "Descartadas por monto:", formatearNumero(stats.DescartadasMonto))
	fmt.Printf("%-25s%9s\n", "Descartadas vacías:", formatearNumero(stats.DescartadasVacias))
	fmt.Printf("%-25s%9s\n", "Descartadas duplicadas:", formatearNumero(stats.DescartadasDuplicadas))

	var pct float64
	if stats.Iniciales > 0 {
		pct = 100.0 * float64(stats.Finales) / float64(stats.Iniciales)
	}
	fmt.Printf("%-25s%9s  (%.1f%% retención)\n",
		"Salida:", formatearNumero(stats.Finales), pct)
}
