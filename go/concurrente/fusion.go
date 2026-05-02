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

	// Consolidación secuencial: nadie más escribe el map, así que NO necesitamos mutex aqui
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
