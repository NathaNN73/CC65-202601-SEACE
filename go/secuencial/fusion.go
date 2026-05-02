// Fusión SECUENCIAL 60/40: implementa la capa concatenate_2 del paper
// Biswas combinando los scores content-based y collaborative en un único
// score final = 0.6×content + 0.4×collab. Sin mutex porque es monohilo.
//
// Estrategia OPCIÓN B (más realista que OPCIÓN A): incluir pares con un
// solo score, usando 0 para el faltante. Muchos proveedores tienen match
// en uno solo de los modelos — descartarlos perdería señal útil. Se aplica
// umbral 0.05 al score final para filtrar el ruido.
package main

import (
	"sort"

	"seace/shared"
)

const (
	pesoContent  = 0.6
	pesoCollab   = 0.4
	umbralFusion = 0.05
)

// FusionarScores une los dos slices de scores por la llave (RUC, Convocatoria),
// calcula el score final ponderado y devuelve las recomendaciones ordenadas
// por ScoreFinal descendente.
func FusionarScores(content []shared.ScoreContent, collab []shared.ScoreCollab) []shared.Recomendacion {
	type clave struct{ ruc, cod string }
	type par struct{ content, collab float64 }

	// Capacidad estimada: la unión es como mucho len(content)+len(collab).
	combinado := make(map[clave]par, len(content)+len(collab))

	for _, s := range content {
		k := clave{s.RUCProveedor, s.CodigoConvocatoria}
		p := combinado[k]
		p.content = s.Score
		combinado[k] = p
	}
	for _, s := range collab {
		k := clave{s.RUCProveedor, s.CodigoConvocatoria}
		p := combinado[k]
		p.collab = s.Score
		combinado[k] = p
	}

	recs := make([]shared.Recomendacion, 0, len(combinado))
	for k, p := range combinado {
		final := pesoContent*p.content + pesoCollab*p.collab
		if final < umbralFusion {
			continue
		}
		recs = append(recs, shared.Recomendacion{
			CodigoConvocatoria: k.cod,
			RUCProveedor:       k.ruc,
			ScoreContent:       p.content,
			ScoreCollab:        p.collab,
			ScoreFinal:         final,
		})
	}

	sort.Slice(recs, func(i, j int) bool {
		return recs[i].ScoreFinal > recs[j].ScoreFinal
	})
	return recs
}
