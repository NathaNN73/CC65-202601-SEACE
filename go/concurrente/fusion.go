// Fusión CONCURRENTE: capa concatenate_2 del paper Biswas, espejo directo
// del módulo Fusion en simulacion.pml.
//
// Regla de oro: máximo UNA goroutine dentro de la zona crítica. Lo
// garantiza sync.Mutex; el contador atómico procesosEnCritica replica
// la variable del Promela y se valida en cada entrada/salida con un
// log.Fatal si alguna vez se ve > 1 (no debería ocurrir, es el assert
// de runtime equivalente a `assert(procesos_en_critica <= 1)`).
//
// Dos goroutines productoras (una por modelo) escriben en el mismo
// map[clave]*par; la sección crítica protege ese map y el contador.
// Tras el wg.Wait() consolidamos los pares en Recomendaciones de forma
// secuencial (no hay contención porque ya nadie más escribe).
package main

import (
	"log"
	"sort"
	"sync"
	"sync/atomic"

	"seace/shared"
)

const (
	pesoContent  = 0.6
	pesoCollab   = 0.4
	umbralFusion = 0.05
)

// FusionarScores combina los scores de los dos modelos con regla de oro
// y devuelve recomendaciones ordenadas por ScoreFinal descendente.
func FusionarScores(content []shared.ScoreContent, collab []shared.ScoreCollab) []shared.Recomendacion {
	type clave struct{ ruc, cod string }
	type par struct{ content, collab float64 }

	pares := make(map[clave]*par, len(content)+len(collab))
	var mu sync.Mutex
	var procesosEnCritica int32 // espejo de la variable homónima en simulacion.pml

	var wg sync.WaitGroup
	wg.Add(2)

	// Goroutine 1: integra los scores content-based al map compartido.
	go func() {
		defer wg.Done()
		for _, s := range content {
			k := clave{s.RUCProveedor, s.CodigoConvocatoria}

			mu.Lock()
			n := atomic.AddInt32(&procesosEnCritica, 1)
			if n > 1 {
				log.Fatalf("REGLA DE ORO VIOLADA: %d goroutines en zona critica (esperado <= 1)", n)
			}

			p, ok := pares[k]
			if !ok {
				p = &par{}
				pares[k] = p
			}
			p.content = s.Score

			atomic.AddInt32(&procesosEnCritica, -1)
			mu.Unlock()
		}
	}()

	// Goroutine 2: integra los scores collaborative al mismo map.
	go func() {
		defer wg.Done()
		for _, s := range collab {
			k := clave{s.RUCProveedor, s.CodigoConvocatoria}

			mu.Lock()
			n := atomic.AddInt32(&procesosEnCritica, 1)
			if n > 1 {
				log.Fatalf("REGLA DE ORO VIOLADA: %d goroutines en zona critica (esperado <= 1)", n)
			}

			p, ok := pares[k]
			if !ok {
				p = &par{}
				pares[k] = p
			}
			p.collab = s.Score

			atomic.AddInt32(&procesosEnCritica, -1)
			mu.Unlock()
		}
	}()

	wg.Wait()

	// Consolidación secuencial: nadie más escribe el map, así que NO se
	// necesita mutex aquí (espejo del Promela: tras la fusión, los procesos
	// han terminado y el resultado es de solo lectura).
	recs := make([]shared.Recomendacion, 0, len(pares))
	for k, p := range pares {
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
