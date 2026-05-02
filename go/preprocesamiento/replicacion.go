// Replicación del PREPROCESAMIENTO: duplica los registros reales hasta
// superar 1,000,000 de filas, cumpliendo la indicación del profesor de
// "replicar a partir de la fuente, sin inventar data". Cada copia conserva
// TODA la información del original (RUC, montos, descripciones, fechas,
// entidades) y solo modifica la clave única añadiendo un sufijo "-R1",
// "-R2", … para preservar la unicidad de identificadores.
//
// Las distribuciones estadísticas (proveedores, categorías, montos, fechas)
// quedan idénticas a las del dataset oficial, por lo que el algoritmo del
// recomendador opera sobre datos representativos. Es etapa monohilo.
package main

import (
	"fmt"
	"log"
	"strconv"

	"seace/shared"
)

// ReplicarOrdenes devuelve un slice con los originales seguidos de (factor-1)
// copias. Cada copia i (1 ≤ i < factor) tiene OrdenElectronica con sufijo
// "-Ri"; el resto de campos es idéntico al original (no se inventa nada).
//
// Casos:
//   - factor <= 1 → devuelve el slice original sin tocar
//   - factor == k → len(salida) = len(ordenes) * k
func ReplicarOrdenes(ordenes []shared.OrdenCompra, factor int) []shared.OrdenCompra {
	if factor <= 1 {
		return ordenes
	}
	salida := make([]shared.OrdenCompra, 0, len(ordenes)*factor)
	salida = append(salida, ordenes...) // los originales se conservan tal cual

	for i := 1; i < factor; i++ {
		sufijo := "-R" + strconv.Itoa(i)
		for _, o := range ordenes {
			// 'o' ya es una copia por valor del struct (range sobre slice de
			// values). El struct OrdenCompra no contiene punteros, así que
			// modificar la copia local no afecta al original.
			o.OrdenElectronica = o.OrdenElectronica + sufijo
			salida = append(salida, o)
			if len(salida)%100_000 == 0 {
				log.Printf("[INFO] ReplicarOrdenes: %s filas generadas", formatearNumero(len(salida)))
			}
		}
	}
	return salida
}

// ReplicarConvocatorias devuelve un slice con los originales seguidos de
// (factor-1) copias. Cada copia i tiene CodigoConvocatoria con sufijo "-Ri";
// el resto de campos se conserva idéntico al original.
func ReplicarConvocatorias(convocatorias []shared.Convocatoria, factor int) []shared.Convocatoria {
	if factor <= 1 {
		return convocatorias
	}
	salida := make([]shared.Convocatoria, 0, len(convocatorias)*factor)
	salida = append(salida, convocatorias...)

	for i := 1; i < factor; i++ {
		sufijo := "-R" + strconv.Itoa(i)
		for _, c := range convocatorias {
			c.CodigoConvocatoria = c.CodigoConvocatoria + sufijo
			salida = append(salida, c)
			if len(salida)%100_000 == 0 {
				log.Printf("[INFO] ReplicarConvocatorias: %s filas generadas", formatearNumero(len(salida)))
			}
		}
	}
	return salida
}

// CalcularFactor devuelve el factor mínimo que aplicar para que el total
// replicado supere estrictamente el objetivo. Si el total actual ya alcanza
// el objetivo, devuelve 1 (no se replica). Si totalActual ≤ 0 también
// devuelve 1 para evitar división por cero.
//
// Fórmula: factor = (objetivo / totalActual) + 1 (división entera).
//
// Ejemplos:
//
//	510_000 → 1_000_000 ⇒ factor 2 (resultado 1,020,000)
//	250_000 → 1_000_000 ⇒ factor 5 (resultado 1,250,000)
//	100_000 → 1_000_000 ⇒ factor 11 (resultado 1,100,000)
func CalcularFactor(totalActual, objetivo int) int {
	if totalActual <= 0 || totalActual >= objetivo {
		return 1
	}
	return objetivo/totalActual + 1
}

// ResumenReplicacion imprime una tabla con los conteos antes/después por
// fuente, el factor aplicado y la verificación de cumplimiento del umbral
// de 1,000,000 filas que exige el profesor.
func ResumenReplicacion(originalesPeru, originalesOSCE, factor int) {
	finalPeru := originalesPeru * factor
	finalOSCE := originalesOSCE * factor
	totalFinal := finalPeru + finalOSCE
	factorStr := fmt.Sprintf("%dx", factor)

	fmt.Println()
	fmt.Println("+---------------------+----------+--------+-------------+")
	fmt.Println("| Fuente              | Original | Factor | Final       |")
	fmt.Println("+---------------------+----------+--------+-------------+")
	fmt.Printf("| %-19s | %8s | %6s | %11s |\n",
		"PERÚ COMPRAS", formatearNumero(originalesPeru), factorStr, formatearNumero(finalPeru))
	fmt.Printf("| %-19s | %8s | %6s | %11s |\n",
		"OSCE", formatearNumero(originalesOSCE), factorStr, formatearNumero(finalOSCE))
	fmt.Println("+---------------------+----------+--------+-------------+")
	fmt.Printf("| %-19s | %8s | %6s | %11s |\n",
		"TOTAL CONSOLIDADO", "", "", formatearNumero(totalFinal))
	fmt.Println("+---------------------+----------+--------+-------------+")
	fmt.Println()

	const umbral = 1_000_000
	if totalFinal > umbral {
		fmt.Printf("Cumplimiento: ✓ Supera %s\n", formatearNumero(umbral))
	} else {
		fmt.Printf("Cumplimiento: ✗ Faltan %s filas para llegar a %s\n",
			formatearNumero(umbral-totalFinal), formatearNumero(umbral))
	}
}
