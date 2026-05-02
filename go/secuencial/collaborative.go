// Modelo collaborative SECUENCIAL: representa la red N3 (NCF) del paper
// Biswas en versión simplificada. Construye la matriz RUC × AcuerdoMarco
// ponderada por TOTAL y deriva un score por (proveedor, convocatoria).
//
// Heurística v1: el score base es la "confianza" del proveedor (su
// participación relativa medida como totalProveedor/maxTotal). Se castiga
// cuando el promedio de venta por categoría del proveedor no llega a la
// mitad del MontoReferencial de la convocatoria — proxy de "no maneja
// montos de ese tamaño".
package main

import (
	"log"

	"seace/shared"
)

const (
	umbralCollab     = 0.05 // mismo umbral de filtrado que content
	factorPenalizado = 0.5  // multiplicador cuando el proveedor no maneja montos grandes
)

// ConstruirMatrizCollab agrupa las ventas históricas por
// (RUCProveedor, AcuerdoMarco) sumando TOTAL. Esta es la "matriz user×item"
// del paper Biswas: el peso codifica la intensidad de la interacción.
func ConstruirMatrizCollab(ordenes []shared.OrdenCompra) map[string]map[string]float64 {
	matriz := make(map[string]map[string]float64, len(ordenes)/30)
	for _, o := range ordenes {
		if o.RUCProveedor == "" || o.AcuerdoMarco == "" || o.Total <= 0 {
			continue
		}
		cats, ok := matriz[o.RUCProveedor]
		if !ok {
			cats = make(map[string]float64, 8)
			matriz[o.RUCProveedor] = cats
		}
		cats[o.AcuerdoMarco] += o.Total
	}
	return matriz
}

// CalcularCollabScores produce un score para cada (proveedor, convocatoria)
// donde el proveedor pasa el umbral. Deduplica convocatorias por código sin
// sufijo "-R<n>" (réplicas idénticas en lo semántico).
//
// Pasos:
//  1. Pre-computar para cada proveedor: total acumulado y promedio por
//     categoría (proxy de "tamaño típico de venta", ya que la matriz no
//     guarda conteo de órdenes individuales).
//  2. maxTotal = max sobre todos los totales de proveedor.
//  3. Para cada par: scoreBase = totalProveedor/maxTotal; aplicar
//     penalización si el promedio del proveedor < MontoReferencial × 0.5.
//  4. Filtrar por umbralCollab.
func CalcularCollabScores(matriz map[string]map[string]float64,
	convocatorias []shared.Convocatoria) []shared.ScoreCollab {

	// 1. Estadísticas por proveedor.
	type estadoProv struct{ total, promedio float64 }
	stats := make(map[string]estadoProv, len(matriz))
	var maxTotal float64
	for ruc, cats := range matriz {
		var total float64
		for _, m := range cats {
			total += m
		}
		if total <= 0 {
			continue
		}
		// "promedio" = monto promedio por categoría del proveedor (proxy de
		// tamaño típico de transacción, dado que la matriz ya está agregada).
		prom := total / float64(len(cats))
		stats[ruc] = estadoProv{total: total, promedio: prom}
		if total > maxTotal {
			maxTotal = total
		}
	}
	if maxTotal == 0 {
		return nil
	}

	// 2. Deduplicar convocatorias por código base.
	type convInfo struct {
		codigoBase       string
		montoReferencial float64
	}
	convsUnicas := make([]convInfo, 0, len(convocatorias)/3)
	vistos := make(map[string]bool, len(convocatorias))
	for _, c := range convocatorias {
		base := stripSufijoR(c.CodigoConvocatoria)
		if base == "" || vistos[base] {
			continue
		}
		vistos[base] = true
		convsUnicas = append(convsUnicas, convInfo{
			codigoBase:       base,
			montoReferencial: c.MontoReferencial,
		})
	}

	// 3. Producto cartesiano con early-exit por proveedor (su scoreBase es
	//    constante, así que si no pasa el umbral lo saltamos completo).
	scores := make([]shared.ScoreCollab, 0, 1_000_000)
	procesados := 0
	totalEsperado := int64(len(stats)) * int64(len(convsUnicas))

	for ruc, st := range stats {
		base := st.total / maxTotal
		if base < umbralCollab {
			continue // ningún score de este proveedor pasaría el umbral
		}
		for _, c := range convsUnicas {
			procesados++
			score := base
			if c.montoReferencial > 0 && st.promedio < c.montoReferencial*0.5 {
				score *= factorPenalizado
			}
			if score < umbralCollab {
				continue
			}
			scores = append(scores, shared.ScoreCollab{
				CodigoConvocatoria: c.codigoBase,
				RUCProveedor:       ruc,
				Score:              score,
			})
			if procesados%50_000_000 == 0 {
				log.Printf("[INFO] CalcularCollabScores: %d/%d pares (%d scores>%.2f)",
					procesados, totalEsperado, len(scores), umbralCollab)
			}
		}
	}
	return scores
}
