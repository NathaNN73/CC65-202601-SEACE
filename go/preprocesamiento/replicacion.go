// Replicación del PREPROCESAMIENTO: duplica los registros reales hasta superar 1,000,000 de filas
package main

import (
	"fmt"
	"log"
	"strconv"

	"seace/shared"
)


func ReplicarOrdenes(ordenes []shared.OrdenCompra, factor int) []shared.OrdenCompra {
	if factor <= 1 {
		return ordenes
	}
	salida := make([]shared.OrdenCompra, 0, len(ordenes)*factor)
	salida = append(salida, ordenes...) 

	for i := 1; i < factor; i++ {
		sufijo := "-R" + strconv.Itoa(i)
		for _, o := range ordenes {
			o.OrdenElectronica = o.OrdenElectronica + sufijo
			salida = append(salida, o)
			if len(salida)%100_000 == 0 {
				log.Printf("[INFO] ReplicarOrdenes: %s filas generadas", formatearNumero(len(salida)))
			}
		}
	}
	return salida
}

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

func CalcularFactor(totalActual, objetivo int) int {
	if totalActual <= 0 || totalActual >= objetivo {
		return 1
	}
	return objetivo/totalActual + 1
}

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
