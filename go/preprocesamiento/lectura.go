// Lectura del PREPROCESAMIENTO: recorre los 51 CSV de PERÚ COMPRAS
// (ReportePCBienes<YYYYMM>.csv, separador ';', UTF-8) y los 8 CSV de OSCE
// (CONOSCE_CONVOCATORIAS_CD<año>.csv), mapea cada fila a los structs de
// shared y descarta filas corruptas con log.Printf (sin panic).
//
// Esta etapa es estrictamente SECUENCIAL: la concurrencia llega después,
// en el recomendador. Aquí solo importa preparar el consolidado.
package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"seace/shared"
)

const (
	DirPERUCOMPRAS = "../../dataset/PERUCOMPRAS"
	DirOSCE        = "../../dataset/OSCE"
	PatronPERU     = "ReportePCBienes*.csv"
	PatronOSCE     = "CONOSCE_CONVOCATORIAS_CD*.csv"
)

// Contadores de filas descartadas durante la lectura. Los actualizan
// LeerOrdenesCompra y LeerConvocatorias; los consume resumenLectura desde
// main.go. Vivir como vars de paquete (no globales compartidas entre
// goroutines) es seguro porque el preprocesamiento corre monohilo.
var (
	descartadasPeru int
	descartadasOSCE int
)

// LeerOrdenesCompra recorre los 51 CSV de PERÚ COMPRAS y devuelve el slice
// con todas las órdenes válidas. Filas mal formadas se descartan y loguean,
// pero no abortan la lectura. Imprime progreso por archivo y un resumen.
func LeerOrdenesCompra() ([]shared.OrdenCompra, error) {
	patron := filepath.Join(DirPERUCOMPRAS, PatronPERU)
	archivos, err := filepath.Glob(patron)
	if err != nil {
		return nil, fmt.Errorf("listando archivos PERU COMPRAS en %s: %w", patron, err)
	}
	if len(archivos) == 0 {
		return nil, fmt.Errorf("no se encontraron archivos en %s", patron)
	}

	var resultado []shared.OrdenCompra
	for _, ruta := range archivos {
		ordenes, descartadas, err := leerArchivoPeru(ruta)
		if err != nil {
			log.Printf("[WARN] archivo %s: %v (saltando archivo completo)", filepath.Base(ruta), err)
			continue
		}
		resultado = append(resultado, ordenes...)
		descartadasPeru += descartadas
		fmt.Printf("✓ %s: %s filas\n", filepath.Base(ruta), formatearNumero(len(ordenes)))
	}

	fmt.Printf("PERU COMPRAS: %s órdenes válidas, %s descartadas\n",
		formatearNumero(len(resultado)), formatearNumero(descartadasPeru))
	return resultado, nil
}

// leerArchivoPeru abre un único CSV de PERÚ COMPRAS, parsea cada fila y
// devuelve las órdenes válidas + el conteo de descartadas. Configura el
// reader con LazyQuotes y FieldsPerRecord=-1 para tolerar inconsistencias.
func leerArchivoPeru(ruta string) ([]shared.OrdenCompra, int, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.Comma = ';'
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	if _, err := reader.Read(); err != nil {
		return nil, 0, fmt.Errorf("leyendo header: %w", err)
	}

	nombre := filepath.Base(ruta)
	var ordenes []shared.OrdenCompra
	descartadas := 0
	linea := 1 // ya se consumió la fila 1 (header)

	for {
		linea++
		fila, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("[WARN] archivo %s linea %d: %v", nombre, linea, err)
			descartadas++
			continue
		}
		orden, err := parsearFilaPeru(fila)
		if err != nil {
			log.Printf("[WARN] archivo %s linea %d: %v", nombre, linea, err)
			descartadas++
			continue
		}
		ordenes = append(ordenes, orden)
	}
	return ordenes, descartadas, nil
}

// parsearFilaPeru mapea las 19 columnas de PERÚ COMPRAS a un shared.OrdenCompra.
// Validaciones duras (rechazan la fila): número de columnas y RUC del proveedor.
// Validaciones blandas (no rechazan): fecha y monto inválidos quedan en cero.
func parsearFilaPeru(fila []string) (shared.OrdenCompra, error) {
	if len(fila) < 19 {
		return shared.OrdenCompra{}, fmt.Errorf("fila con %d columnas, se esperaban 19", len(fila))
	}
	rucProveedor := strings.TrimSpace(fila[1])
	if !shared.ValidarRUC(rucProveedor) {
		return shared.OrdenCompra{}, fmt.Errorf("RUC proveedor inválido: %q", rucProveedor)
	}
	fecha, _ := shared.ParsearFecha(fila[10])  // fecha inválida → time.Time{}
	total, _ := shared.LimpiarMonto(fila[14])  // monto inválido → 0.0
	return shared.OrdenCompra{
		RUCProveedor:       rucProveedor,
		Proveedor:          strings.TrimSpace(fila[2]),
		RUCEntidad:         strings.TrimSpace(fila[3]),
		Entidad:            strings.TrimSpace(fila[4]),
		AcuerdoMarco:       strings.TrimSpace(fila[18]),
		Total:              total,
		FechaFormalizacion: fecha,
		Estado:             strings.TrimSpace(fila[8]),
		OrdenElectronica:   strings.TrimSpace(fila[6]),
	}, nil
}

// LeerConvocatorias recorre los 8 CSV de OSCE y devuelve las convocatorias
// válidas. Mismo patrón que LeerOrdenesCompra: errores de fila no abortan.
func LeerConvocatorias() ([]shared.Convocatoria, error) {
	patron := filepath.Join(DirOSCE, PatronOSCE)
	archivos, err := filepath.Glob(patron)
	if err != nil {
		return nil, fmt.Errorf("listando archivos OSCE en %s: %w", patron, err)
	}
	if len(archivos) == 0 {
		return nil, fmt.Errorf("no se encontraron archivos en %s", patron)
	}

	var resultado []shared.Convocatoria
	for _, ruta := range archivos {
		convs, descartadas, err := leerArchivoOSCE(ruta)
		if err != nil {
			log.Printf("[WARN] archivo %s: %v (saltando archivo completo)", filepath.Base(ruta), err)
			continue
		}
		resultado = append(resultado, convs...)
		descartadasOSCE += descartadas
		fmt.Printf("✓ %s: %s filas\n", filepath.Base(ruta), formatearNumero(len(convs)))
	}

	fmt.Printf("OSCE: %s convocatorias válidas, %s descartadas\n",
		formatearNumero(len(resultado)), formatearNumero(descartadasOSCE))
	return resultado, nil
}

// leerArchivoOSCE es el equivalente de leerArchivoPeru para los CSV del OSCE.
func leerArchivoOSCE(ruta string) ([]shared.Convocatoria, int, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.Comma = ';'
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	if _, err := reader.Read(); err != nil {
		return nil, 0, fmt.Errorf("leyendo header: %w", err)
	}

	nombre := filepath.Base(ruta)
	var convs []shared.Convocatoria
	descartadas := 0
	linea := 1

	for {
		linea++
		fila, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("[WARN] archivo %s linea %d: %v", nombre, linea, err)
			descartadas++
			continue
		}
		conv, err := parsearFilaOSCE(fila)
		if err != nil {
			log.Printf("[WARN] archivo %s linea %d: %v", nombre, linea, err)
			descartadas++
			continue
		}
		convs = append(convs, conv)
	}
	return convs, descartadas, nil
}

// parsearFilaOSCE mapea las 28 columnas del CSV OSCE a shared.Convocatoria.
// Validación dura: número de columnas y RUC de la entidad. Fechas y montos
// inválidos no rechazan la fila (quedan en cero).
func parsearFilaOSCE(fila []string) (shared.Convocatoria, error) {
	if len(fila) < 28 {
		return shared.Convocatoria{}, fmt.Errorf("fila con %d columnas, se esperaban 28", len(fila))
	}
	entidadRUC := strings.TrimSpace(fila[1])
	if !shared.ValidarRUC(entidadRUC) {
		return shared.Convocatoria{}, fmt.Errorf("RUC entidad inválido: %q", entidadRUC)
	}
	monto, _ := shared.LimpiarMonto(fila[12])
	fecha, _ := shared.ParsearFecha(fila[25])
	return shared.Convocatoria{
		CodigoConvocatoria: strings.TrimSpace(fila[4]),
		EntidadRUC:         entidadRUC,
		Entidad:            strings.TrimSpace(fila[2]),
		TipoEntidad:        strings.TrimSpace(fila[3]),
		DescripcionProceso: strings.TrimSpace(fila[5]),
		DescripcionItem:    strings.TrimSpace(fila[14]),
		ItemCubso:          strings.TrimSpace(fila[19]),
		ObjetoContractual:  strings.TrimSpace(fila[8]),
		Sector:             strings.TrimSpace(fila[9]),
		MontoReferencial:   monto,
		Departamento:       strings.TrimSpace(fila[22]),
		FechaConvocatoria:  fecha,
	}, nil
}

// resumenLectura imprime una tabla con totales por fuente y la diferencia
// hasta el umbral de 1,000,000 que exige el profesor (la cubre la replicación 2×).
func resumenLectura(numOrdenes, numConvocatorias, descartadasPeru, descartadasOSCE int) {
	total := numOrdenes + numConvocatorias
	fmt.Println()
	fmt.Println("+------------------------------+----------+")
	fmt.Println("| Fuente                       |   Filas  |")
	fmt.Println("+------------------------------+----------+")
	fmt.Printf("| %-28s | %8s |\n", "PERU COMPRAS (validas)", formatearNumero(numOrdenes))
	fmt.Printf("| %-28s | %8s |\n", "PERU COMPRAS (descartadas)", formatearNumero(descartadasPeru))
	fmt.Printf("| %-28s | %8s |\n", "OSCE (validas)", formatearNumero(numConvocatorias))
	fmt.Printf("| %-28s | %8s |\n", "OSCE (descartadas)", formatearNumero(descartadasOSCE))
	fmt.Println("+------------------------------+----------+")
	fmt.Printf("| %-28s | %8s |\n", "TOTAL CONSOLIDADO", formatearNumero(total))
	fmt.Println("+------------------------------+----------+")

	const umbral = 1_000_000
	if total < umbral {
		faltan := umbral - total
		fmt.Printf("Faltan %s filas para llegar a 1,000,000 (la replicación 2× lo cubrirá).\n",
			formatearNumero(faltan))
	} else {
		fmt.Println("✓ Ya supera 1,000,000 filas (sin necesidad de replicar).")
	}
}

// formatearNumero devuelve la representación decimal de n con coma como
// separador de miles. No usa locale del sistema para que la salida sea
// reproducible entre máquinas.
func formatearNumero(n int) string {
	if n < 0 {
		return "-" + formatearNumero(-n)
	}
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return formatearNumero(n/1000) + "," + fmt.Sprintf("%03d", n%1000)
}
