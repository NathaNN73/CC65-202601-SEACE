// Modelo collaborative CONCURRENTE: red N3 (NCF) del paper Biswas.
//
// Decisión de diseño OPCIÓN A: NO se paraleliza internamente. Razón:
//   - En la versión secuencial este modelo tomó 1.40 s sobre 75 s totales
//     (~2 % del tiempo); el cuello de botella es content-based, no collab.
//   - Lanzar un Worker Pool aquí añadiría overhead de goroutines y canales
//     que probablemente excede el ahorro paralelizando 1.4 s.
//   - El paralelismo "real" lo aporta el fan-out en main.go, donde este
//     CollabWorker corre EN PARALELO con ContentWorker (espejo de
//     simulacion.pml: dos procesos independientes que producen scores).
//
// El código de las dos funciones es idéntico al de secuencial/collaborative.go
// para que la comparación de tiempos no se vea afectada por diferencias de
// algoritmo.
package main

import (
	"log"

	"seace/shared"
)

const (
	umbralCollab     = 0.05
	factorPenalizado = 0.5
)

// ConstruirMatrizCollab — IDÉNTICA al secuencial.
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

// CalcularCollabScores — IDÉNTICA al secuencial. Corre dentro del goroutine
// CollabWorker de main.go, en paralelo a ContentWorker.
func CalcularCollabScores(matriz map[string]map[string]float64,
	convocatorias []shared.Convocatoria) []shared.ScoreCollab {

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
		prom := total / float64(len(cats))
		stats[ruc] = estadoProv{total: total, promedio: prom}
		if total > maxTotal {
			maxTotal = total
		}
	}
	if maxTotal == 0 {
		return nil
	}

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

	scores := make([]shared.ScoreCollab, 0, 1_000_000)
	procesados := 0
	totalEsperado := int64(len(stats)) * int64(len(convsUnicas))

	for ruc, st := range stats {
		base := st.total / maxTotal
		if base < umbralCollab {
			continue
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
