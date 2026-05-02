// Benchmark del recomendador: ejecuta los binarios secuencial y concurrente
// N veces (10-15 iteraciones), descarta valores extremos con media truncada
// y calcula speedup = T_secuencial / T_concurrente. Captura uso de memoria
// con runtime.MemStats para evidenciar mejora de recursos (competencia ética).
package main

func main() {
	// TODO: implementar — bucle de N corridas por modo, recolectar tiempos,
	// aplicar media truncada (descartar mejor y peor), reportar speedup
	// y leer runtime.MemStats antes/después de cada corrida.
}
