package shared

import (
	"strconv"
	"strings"
	"time"
)

// ParsearFecha convierte una fecha en string (formatos PERÚ COMPRAS / OSCE a time.Time. 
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

/* 
ValidarRUC verifica que el RUC peruano tenga 11 dígitos numéricos y que su
 prefijo de dos dígitos esté entre los oficialmente válidos:
   - 10: persona natural con negocio
   - 15: persona natural no domiciliada
   - 17: persona jurídica no domiciliada
   - 20: persona jurídica
*/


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

// NormalizarTexto deja el texto en minúsculas, sin tildes ni puntuación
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


func Tokenizar(texto string) []string {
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

func LimpiarMonto(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0.0, nil
	}
	
	s = strings.TrimPrefix(s, "S/.")
	s = strings.TrimPrefix(s, "S/")
	s = strings.TrimSpace(s)
	
	if strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0.0, err
	}
	return v, nil
}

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
