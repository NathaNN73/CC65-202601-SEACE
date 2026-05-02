// Modelo content-based CONCURRENTE: red N1 del paper Biswas implementada
// con un Worker Pool de N goroutines 

package main

import (
	"log"
	"strings"
	"sync"

	"seace/shared"
)

const umbralContent = 0.05

func ConstruirPerfilesProveedores(ordenes []shared.OrdenCompra) map[string][]string {
	cache := make(map[string][]string, 256)
	tokensPorRuc := make(map[string]map[string]struct{}, len(ordenes)/30)

	for _, o := range ordenes {
		if o.RUCProveedor == "" || o.AcuerdoMarco == "" {
			continue
		}
		toks, ok := cache[o.AcuerdoMarco]
		if !ok {
			toks = shared.Tokenizar(o.AcuerdoMarco)
			cache[o.AcuerdoMarco] = toks
		}
		set, ok := tokensPorRuc[o.RUCProveedor]
		if !ok {
			set = make(map[string]struct{}, 16)
			tokensPorRuc[o.RUCProveedor] = set
		}
		for _, t := range toks {
			set[t] = struct{}{}
		}
	}

	result := make(map[string][]string, len(tokensPorRuc))
	for ruc, set := range tokensPorRuc {
		slice := make([]string, 0, len(set))
		for t := range set {
			slice = append(slice, t)
		}
		result[ruc] = slice
	}
	return result
}

func TokenizarConvocatorias(convs []shared.Convocatoria) map[string][]string {
	result := make(map[string][]string, 50_000)
	for _, c := range convs {
		base := stripSufijoR(c.CodigoConvocatoria)
		if base == "" {
			continue
		}
		if _, ya := result[base]; ya {
			continue
		}
		texto := strings.TrimSpace(c.DescripcionItem)
		if texto == "" {
			texto = strings.TrimSpace(c.DescripcionProceso)
		}
		if texto == "" {
			continue
		}
		toks := shared.Tokenizar(texto)
		if len(toks) == 0 {
			continue
		}
		result[base] = toks
	}
	return result
}

func CalcularContentScoresConcurrente(perfiles, tokensConv map[string][]string, numWorkers int) []shared.ScoreContent {
	if numWorkers < 1 {
		numWorkers = 1
	}
	type set = map[string]struct{}

	// Pre-construir sets una sola vez (read-only para los workers).
	perfilesSets := make(map[string]set, len(perfiles))
	for ruc, toks := range perfiles {
		s := make(set, len(toks))
		for _, t := range toks {
			s[t] = struct{}{}
		}
		perfilesSets[ruc] = s
	}
	convsSets := make(map[string]set, len(tokensConv))
	for cod, toks := range tokensConv {
		s := make(set, len(toks))
		for _, t := range toks {
			s[t] = struct{}{}
		}
		convsSets[cod] = s
	}

	type tarea struct {
		ruc string
		set set
	}
	tareas := make(chan tarea, numWorkers*4)
	resultados := make(chan shared.ScoreContent, numWorkers*1024)

	// Lanzar el work pool
	var wg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for t := range tareas {
				if len(t.set) == 0 {
					continue
				}
				for cod, convSet := range convsSets {
					if len(convSet) == 0 {
						continue
					}
					// Inline Jaccard: iterar set más chico contra el grande.
					small, big := t.set, convSet
					if len(big) < len(small) {
						small, big = convSet, t.set
					}
					inter := 0
					for tok := range small {
						if _, ok := big[tok]; ok {
							inter++
						}
					}
					if inter == 0 {
						continue
					}
					union := len(t.set) + len(convSet) - inter
					score := float64(inter) / float64(union)
					if score < umbralContent {
						continue
					}
					resultados <- shared.ScoreContent{
						CodigoConvocatoria: cod,
						RUCProveedor:       t.ruc,
						Score:              score,
					}
				}
			}
		}(w)
	}

	//Productor: distribuye tareas (un proveedor por tarea) y cierra el canal
	go func() {
		for ruc, s := range perfilesSets {
			tareas <- tarea{ruc: ruc, set: s}
		}
		close(tareas)
	}()

	// Cierre del canal de resultados al terminar todos los workers
	go func() {
		wg.Wait()
		close(resultados)
	}()

	// Recolección secuencial (un solo consumidor del canal)
	scores := make([]shared.ScoreContent, 0, 2_500_000)
	progreso := 0
	for r := range resultados {
		scores = append(scores, r)
		progreso++
		if progreso%500_000 == 0 {
			log.Printf("[INFO] CalcularContentScoresConcurrente: %d scores recolectados", progreso)
		}
	}
	return scores
}

func stripSufijoR(codigo string) string {
	i := strings.LastIndex(codigo, "-R")
	if i < 0 {
		return codigo
	}
	suf := codigo[i+2:]
	if len(suf) == 0 {
		return codigo
	}
	for _, r := range suf {
		if r < '0' || r > '9' {
			return codigo
		}
	}
	return codigo[:i]
}
