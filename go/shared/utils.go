// Package shared — helpers puros y thread-safe usados tanto por el
// preprocesamiento como por el recomendador (secuencial y concurrente):
// parseo de fechas, validación de RUC peruano, normalización y tokenización
// de texto libre, limpieza de montos en soles y similitud de Jaccard.
//
// Ninguna función mantiene estado global ni mapas/slices compartidos, por lo
// que todas pueden invocarse de forma segura desde múltiples goroutines.
package shared

import (
	"strconv"
	"strings"
	"time"
)

// ParsearFecha convierte una fecha en string (formatos PERÚ COMPRAS / OSCE) a
// time.Time. Acepta varios layouts comunes en los datasets:
//   - "2006-01-02 15:04:05" (datetime ISO con espacio, formato dominante)
//   - "2006-01-02"          (solo fecha)
//   - "02/01/2006"          (formato legacy DD/MM/YYYY)
//   - "02/01/2006 15:04:05" (legacy con hora)
//
// Si la string está vacía devuelve time.Time{} con error nil (campo opcional).
// Si ningún layout aplica, devuelve el último error de time.Parse para que el
// llamador pueda decidir si descarta la fila o usa la fecha cero.
func ParsearFecha(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	formatos := []string{
		"2006-01-02 15:04:05",
		"2006-01-02",
		"02/01/2006 15:04:05",
		"02/01/2006",
	}
	var ultimoErr error
	for _, f := range formatos {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		} else {
			ultimoErr = err
		}
	}
	return time.Time{}, ultimoErr
}

// ValidarRUC verifica que el RUC peruano tenga 11 dígitos numéricos y que su
// prefijo de dos dígitos esté entre los oficialmente válidos:
//   - 10: persona natural con negocio
//   - 15: persona natural no domiciliada
//   - 17: persona jurídica no domiciliada
//   - 20: persona jurídica
//
// NO calcula el dígito verificador módulo 11 (queda como mejora opcional).
func ValidarRUC(ruc string) bool {
	if len(ruc) != 11 {
		return false
	}
	for _, r := range ruc {
		if r < '0' || r > '9' {
			return false
		}
	}
	switch ruc[:2] {
	case "10", "15", "17", "20":
		return true
	}
	return false
}

// NormalizarTexto deja el texto en minúsculas, sin tildes ni puntuación, listo
// para tokenizar en el modelo content-based. Aplica en una sola pasada:
//  1. minúsculas (incluye Á→á, Ñ→ñ vía Unicode)
//  2. quita tildes: á→a, é→e, í→i, ó→o, ú→u, ü→u, ñ→n
//  3. descarta cualquier carácter que no sea letra ASCII tratándolo como espacio
//  4. colapsa espacios múltiples y elimina los de inicio/fin
//
// Ejemplo: "Servicio de Atención Médica!!" → "servicio de atencion medica"
func NormalizarTexto(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	espacioPendiente := false // true cuando ya escribimos algo y vimos un separador
	tieneContenido := false
	for _, r := range s {
		switch r {
		case 'á':
			r = 'a'
		case 'é':
			r = 'e'
		case 'í':
			r = 'i'
		case 'ó':
			r = 'o'
		case 'ú', 'ü':
			r = 'u'
		case 'ñ':
			r = 'n'
		}
		if r >= 'a' && r <= 'z' {
			if espacioPendiente {
				b.WriteByte(' ')
				espacioPendiente = false
			}
			b.WriteRune(r)
			tieneContenido = true
		} else if tieneContenido {
			// cualquier otra cosa (espacio, puntuación, dígito, símbolo) actúa
			// como separador, pero solo lo emitimos cuando llegue la siguiente letra
			espacioPendiente = true
		}
	}
	return b.String()
}

// Tokenizar normaliza el texto, lo divide por espacios y filtra ruido para
// alimentar el modelo content-based. Descarta tokens más cortos que 3
// caracteres (artículos, preposiciones cortas) y una lista de stopwords en
// español. El slice de salida no contiene duplicados, lo que es un requisito
// previo para que SimilitudJaccard sea correcta.
func Tokenizar(texto string) []string {
	// Stopwords ya en su forma normalizada (sin tildes), porque el texto que
	// vamos a comparar también está normalizado. "serán" → "seran".
	stopwords := map[string]struct{}{
		"de": {}, "la": {}, "el": {}, "en": {}, "y": {}, "a": {},
		"los": {}, "las": {}, "del": {}, "para": {}, "con": {}, "por": {},
		"que": {}, "al": {}, "se": {}, "un": {}, "una": {}, "es": {},
		"su": {}, "sus": {}, "lo": {}, "como": {}, "todo": {}, "todos": {},
		"este": {}, "esta": {}, "estos": {}, "estas": {}, "ser": {},
		"son": {}, "sera": {}, "seran": {},
	}
	normalizado := NormalizarTexto(texto)
	if normalizado == "" {
		return nil
	}
	partes := strings.Fields(normalizado)
	vistos := make(map[string]struct{}, len(partes))
	salida := make([]string, 0, len(partes))
	for _, t := range partes {
		if len(t) < 3 {
			continue
		}
		if _, ok := stopwords[t]; ok {
			continue
		}
		if _, ok := vistos[t]; ok {
			continue
		}
		vistos[t] = struct{}{}
		salida = append(salida, t)
	}
	return salida
}

// LimpiarMonto convierte un monto en soles peruanos (string) a float64.
// Acepta los formatos vistos en PERÚ COMPRAS y OSCE:
//
//	"1234.56"  →  1234.56
//	"1,234.56" →  1234.56  (la coma es separador de miles)
//	"S/ 1234.56" / "S/. 1,234.56" → se descarta el símbolo de moneda
//
// Si la entrada está vacía devuelve 0.0 sin error (campo opcional). Si tras
// la limpieza no es un número válido devuelve 0.0 con el error de strconv.
func LimpiarMonto(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0.0, nil
	}
	// Quitar símbolo de moneda en orden: primero "S/." (más específico), luego "S/".
	s = strings.TrimPrefix(s, "S/.")
	s = strings.TrimPrefix(s, "S/")
	s = strings.TrimSpace(s)
	// Si hay punto decimal asumimos que las comas son separador de miles.
	// Si solo hay comas, no asumimos nada (el parse fallará y devolveremos error).
	if strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0.0, err
	}
	return v, nil
}

// SimilitudJaccard calcula |A∩B| / |A∪B| sobre dos slices de tokens. Es la
// función núcleo del modelo content-based (red N1 del paper Biswas en su
// versión simplificada). El resultado está en el intervalo [0.0, 1.0]:
//   - 0.0 cuando no hay términos en común (o ambos slices están vacíos)
//   - 1.0 cuando el conjunto de tokens es idéntico
//
// Tolera duplicados en los slices de entrada (los deduplica internamente),
// aunque idealmente Tokenizar ya entrega tokens únicos.
func SimilitudJaccard(tokensA, tokensB []string) float64 {
	if len(tokensA) == 0 && len(tokensB) == 0 {
		return 0.0
	}
	setA := make(map[string]struct{}, len(tokensA))
	for _, t := range tokensA {
		setA[t] = struct{}{}
	}
	setB := make(map[string]struct{}, len(tokensB))
	interseccion := 0
	for _, t := range tokensB {
		if _, ya := setB[t]; ya {
			continue
		}
		setB[t] = struct{}{}
		if _, ok := setA[t]; ok {
			interseccion++
		}
	}
	union := len(setA) + len(setB) - interseccion
	if union == 0 {
		return 0.0
	}
	return float64(interseccion) / float64(union)
}
