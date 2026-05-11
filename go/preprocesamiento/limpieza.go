package main

import (
	"fmt"
	"log"
	"strings"

	"seace/shared"
)

type EstadisticasLimpieza struct {
	Iniciales             int
	Finales               int
	DescartadasEstado     int
	DescartadasMonto      int
	DescartadasVacias     int
	DescartadasDuplicadas int
}

const (
	montoMin = 0.0
	montoMax = 50_000_000.0
)

func LimpiarOrdenes(ordenes []shared.OrdenCompra) ([]shared.OrdenCompra, EstadisticasLimpieza) {
	stats := EstadisticasLimpieza{Iniciales: len(ordenes)}
	salida := make([]shared.OrdenCompra, 0, len(ordenes))
	vistos := make(map[string]bool, len(ordenes))

	for _, o := range ordenes {
		// Filtro estado: solo ACEPTADA representa una transacción real.
		if strings.ToUpper(strings.TrimSpace(o.Estado)) != "ACEPTADA" {
			stats.DescartadasEstado++
			continue
		}
		// Filtro monto: ≤0 (regalo/error) o >50M (outlier).
		if o.Total <= montoMin || o.Total > montoMax {
			stats.DescartadasMonto++
			continue
		}
		// Filtro vacíos: sin proveedor o sin categoría no hay entrada útil para el modelo collaborative.
		if strings.TrimSpace(o.RUCProveedor) == "" || strings.TrimSpace(o.AcuerdoMarco) == "" {
			stats.DescartadasVacias++
			continue
		}
		// Normalización a mayúsculas en los campos que se van a agrupar o filtrar más adelante (ahorra colisiones por capitalización).
		o.AcuerdoMarco = strings.ToUpper(strings.TrimSpace(o.AcuerdoMarco))
		o.Estado = strings.ToUpper(strings.TrimSpace(o.Estado))
		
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


func LimpiarConvocatorias(convocatorias []shared.Convocatoria) ([]shared.Convocatoria, EstadisticasLimpieza) {
	stats := EstadisticasLimpieza{Iniciales: len(convocatorias)}
	salida := make([]shared.Convocatoria, 0, len(convocatorias))
	vistos := make(map[string]bool, len(convocatorias))

	for _, c := range convocatorias {
		// si AMBAS están vacías no hay texto que tokenizar; si solo una está vacía conservamos la fila.
		desProc := strings.TrimSpace(c.DescripcionProceso)
		desItem := strings.TrimSpace(c.DescripcionItem)
		if desProc == "" && desItem == "" {
			stats.DescartadasVacias++
			continue
		}
		// Filtro monto
		if c.MontoReferencial <= montoMin || c.MontoReferencial > montoMax {
			stats.DescartadasMonto++
			continue
		}
		// Filtro campos críticos
		if strings.TrimSpace(c.CodigoConvocatoria) == "" || strings.TrimSpace(c.EntidadRUC) == "" {
			stats.DescartadasVacias++
			continue
		}
		// Normalización a mayúsculas en los categóricos 
		c.ObjetoContractual = strings.ToUpper(strings.TrimSpace(c.ObjetoContractual))
		c.TipoEntidad = strings.ToUpper(strings.TrimSpace(c.TipoEntidad))
		c.Sector = strings.ToUpper(strings.TrimSpace(c.Sector))
		c.Departamento = strings.ToUpper(strings.TrimSpace(c.Departamento))
		// Dedup por CodigoConvocatoria.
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
