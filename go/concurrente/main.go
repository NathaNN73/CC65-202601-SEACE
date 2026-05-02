// Punto de entrada del modo CONCURRENTE del recomendador híbrido SEACE.
// Carga el CSV ya preparado por la etapa de preprocesamiento
// (go/datos_procesados/consolidado.csv) y mide el tiempo SOLO del algoritmo
// del recomendador ejecutado con goroutines (ContentWorker + CollabWorker),
// Worker Pool, sync.WaitGroup y sync.Mutex (regla de oro). La carga del CSV
// queda fuera del cronómetro para que el benchmark mida únicamente el
// algoritmo, no la E/S.
package main

func main() {
	// TODO: implementar:
	//  1) cargar consolidado.csv en memoria (fuera del cronómetro)
	//  2) t0 := time.Now()
	//  3) lanzar contentWorker y collabWorker como goroutines,
	//     comunicarlas por canales (ch_content, ch_collab,
	//     content_scores, collab_scores) — espejo del simulacion.pml
	//  4) fusionarConcurrente con WaitGroup.Wait() y Mutex
	//  5) reportar time.Since(t0) como T_concurrente
}
