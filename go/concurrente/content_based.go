// Goroutine ContentWorker: representa la red N1 (CNN/Word2Vec) del paper
// Biswas. Consume convocatorias del canal ch_content y publica scores
// content-based en el canal content_scores (mismo nombre que en simulacion.pml).
package main

func contentWorker() {
	// TODO: implementar — for-range sobre ch_content, calcular Jaccard
	// y enviar resultado a content_scores; señalar fin con WaitGroup.Done
}
