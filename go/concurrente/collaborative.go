// Goroutine CollabWorker: representa la red N3 (NCF) del paper Biswas.
// Consume órdenes del canal ch_collab, mantiene la matriz proveedor×categoría
// y publica scores colaborativos en collab_scores (espejo de simulacion.pml).
package main

func collabWorker() {
	// TODO: implementar — for-range sobre ch_collab, actualizar matriz
	// y enviar score a collab_scores; señalar fin con WaitGroup.Done
}
