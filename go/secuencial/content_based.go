// Modelo content-based SECUENCIAL: representa la red N1 (CNN sobre Word2Vec)
// del paper Biswas en versión simplificada usando tokenización + similitud
// de Jaccard. Compara el perfil del proveedor (categorías históricas) contra
// la descripción de cada convocatoria.
//
// Estrategia para que el cómputo sea factible sobre 1.2M filas:
//   1. Cachear la tokenización de cada AcuerdoMarco/descripción (son
//      categóricos con poca variedad real).
//   2. Deduplicar convocatorias por código sin sufijo "-R<n>" (las réplicas
//      del preprocesamiento producen el mismo texto).
//   3. Pre-construir los conjuntos de tokens como map[string]struct{} una sola
//      vez, evitando los allocs por par que hace shared.SimilitudJaccard.
package main

import (
	"log"
	"strings"

	"seace/shared"
)

// umbralContent: scores por debajo no se emiten (filtra ruido).
const umbralContent = 0.05

// ConstruirPerfilesProveedores agrupa todas las categorías (AcuerdoMarco)
// que cada RUC ha vendido y las tokeniza, deduplicando tokens por proveedor.
// El perfil resultante es la "huella semántica" del proveedor para Jaccard.
func ConstruirPerfilesProveedores(ordenes []shared.OrdenCompra) map[string][]string {
	cache := make(map[string][]string, 256)               // tokens por AcuerdoMarco (categórico)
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

	// Convertir set→slice (la API pública es []string como pidió la spec).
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

// TokenizarConvocatorias tokeniza la descripción de cada convocatoria
// (DescripcionItem o DescripcionProceso si la primera está vacía) y deduplica
// por código sin sufijo "-R<n>": las réplicas tienen idéntico contenido.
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

// CalcularContentScores hace el producto cartesiano (proveedor × convocatoria)
// con Jaccard inline. Pre-construye los sets de tokens una vez para evitar
// las dos asignaciones de map que hace shared.SimilitudJaccard por llamada;
// matemáticamente es la misma operación, solo que sin allocs en el hot loop.
func CalcularContentScores(perfiles, tokensConv map[string][]string) []shared.ScoreContent {
	// Pre-construir sets una sola vez.
	type set = map[string]struct{}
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

	scores := make([]shared.ScoreContent, 0, 1_000_000)
	pares := 0
	totalEsperado := int64(len(perfilesSets)) * int64(len(convsSets))

	for ruc, perfilSet := range perfilesSets {
		if len(perfilSet) == 0 {
			continue
		}
		for cod, convSet := range convsSets {
			pares++
			if len(convSet) == 0 {
				continue
			}
			// Iterar el set más pequeño contra el más grande (Jaccard simétrico).
			small, big := perfilSet, convSet
			if len(convSet) < len(perfilSet) {
				small, big = convSet, perfilSet
			}
			inter := 0
			for t := range small {
				if _, ok := big[t]; ok {
					inter++
				}
			}
			if inter == 0 {
				continue
			}
			union := len(perfilSet) + len(convSet) - inter
			score := float64(inter) / float64(union)
			if score < umbralContent {
				continue
			}
			scores = append(scores, shared.ScoreContent{
				CodigoConvocatoria: cod,
				RUCProveedor:       ruc,
				Score:              score,
			})
			if pares%50_000_000 == 0 {
				log.Printf("[INFO] CalcularContentScores: %d/%d pares (%d scores>%.2f)",
					pares, totalEsperado, len(scores), umbralContent)
			}
		}
	}
	return scores
}

// stripSufijoR elimina el sufijo "-R<n>" añadido en la replicación,
// devolviendo el código base. "OCAM-2021-99-55-0-R3" → "OCAM-2021-99-55-0".
// Si no hay sufijo, devuelve el código tal cual.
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
