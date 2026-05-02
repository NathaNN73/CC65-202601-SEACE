// Punto de entrada del modo SECUENCIAL del recomendador híbrido SEACE.
// Carga el CSV ya preparado por la etapa de preprocesamiento
// (go/datos_procesados/consolidado.csv) y mide el tiempo SOLO del algoritmo
// del recomendador (content-based → collaborative → fusión 60/40), sin
// incluir la lectura del CSV ni la limpieza, para servir como línea base
// del speedup frente a la versión concurrente.
package main

func main() {
	// TODO: implementar:
	//  1) cargar consolidado.csv en memoria (fuera del cronómetro)
	//  2) t0 := time.Now()
	//  3) calcularContentScore -> calcularCollabScore -> fusionar (en orden,
	//     un solo hilo)
	//  4) reportar time.Since(t0) como T_secuencial
}
