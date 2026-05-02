// Package shared define las estructuras de datos comunes a las versiones
// secuencial y concurrente: órdenes de compra de PERÚ COMPRAS, convocatorias
// del OSCE, los scores parciales de cada modelo y la recomendación final
// fusionada (capa concatenate_2 del paper Biswas, score = 0.6×content + 0.4×collab).
package shared

import "time"

// OrdenCompra representa una fila útil del dataset PERÚ COMPRAS
// (archivos ReportePCBienes<YYYYMM>.csv, separador ';', UTF-8).
// Es el insumo del modelo COLLABORATIVE: la matriz proveedor × categoría
// se construye agregando TOTAL por (RUC_PROVEEDOR, ACUERDO_MARCO).
type OrdenCompra struct {
	RUCProveedor       string    // columna RUC_PROVEEDOR — clave del modelo collaborative (11 dígitos)
	Proveedor          string    // columna PROVEEDOR — razón social del proveedor
	RUCEntidad         string    // columna RUC_ENTIDAD — llave de unión con OSCE.entidad_ruc
	Entidad            string    // columna ENTIDAD — razón social de la entidad pública
	AcuerdoMarco       string    // columna ACUERDO_MARCO — categoría del producto (insumo collaborative)
	Total              float64   // columna TOTAL — monto en soles, peso de la interacción
	FechaFormalizacion time.Time // columna FECHA_FORMALIZACIÓN — para decay temporal
	Estado             string    // columna ESTADO_ORDEN_ELECTRÓNICA — solo "ACEPTADA" entra al modelo
	OrdenElectronica   string    // columna ORDEN_ELECTRÓNICA — clave única (recibe sufijo "-R1" en la replicación 2×)
}

// Convocatoria representa una fila útil del dataset OSCE
// (archivos CONOSCE_CONVOCATORIAS_CD<año>.xlsx).
// Es el insumo del modelo CONTENT-BASED: los campos textuales se tokenizan
// y se calcula similitud de Jaccard contra el perfil del proveedor.
type Convocatoria struct {
	CodigoConvocatoria string    // columna codigoconvocatoria — clave única (recibe sufijo "-R1" en la replicación 2×)
	EntidadRUC         string    // columna entidad_ruc — llave de unión con PERÚ COMPRAS.RUC_ENTIDAD
	Entidad            string    // columna entidad — razón social de la entidad convocante
	TipoEntidad        string    // columna tipoentidad — Gobierno Nacional / Regional / Local
	DescripcionProceso string    // columna descripcion_proceso — texto libre para NLP
	DescripcionItem    string    // columna descripcion_item — texto libre para NLP (insumo principal del content-based)
	ItemCubso          string    // columna itemcubso — texto libre con código CUBSO
	ObjetoContractual  string    // columna objetocontractual — Bien / Servicio / Obra
	Sector             string    // columnas SECTOR / NIVEL DE GOBIERNO — sector institucional
	MontoReferencial   float64   // columna montoreferencial — peso económico en soles
	Departamento       string    // columna departamento_item — geografía
	FechaConvocatoria  time.Time // columna fecha_convocatoria — para decay temporal
}

// ScoreContent es la salida de la goroutine ContentWorker (red N1 del paper Biswas).
// Score normalizado en [0.0, 1.0] que mide la afinidad textual entre el perfil
// del proveedor y la convocatoria, calculado con similitud de Jaccard.
type ScoreContent struct {
	CodigoConvocatoria string  // identifica la convocatoria evaluada
	RUCProveedor       string  // identifica al proveedor candidato
	Score              float64 // similitud content-based ∈ [0.0, 1.0]
}

// ScoreCollab es la salida de la goroutine CollabWorker (red N3 del paper Biswas).
// Score normalizado en [0.0, 1.0] derivado de la matriz proveedor × ACUERDO_MARCO
// ponderada por TOTAL.
type ScoreCollab struct {
	CodigoConvocatoria string  // identifica la convocatoria evaluada
	RUCProveedor       string  // identifica al proveedor candidato
	Score              float64 // afinidad collaborative ∈ [0.0, 1.0]
}

// Recomendacion es la salida final fusionada (capa concatenate_2 del paper Biswas).
// Se produce dentro de la región crítica protegida por sync.Mutex en la versión
// concurrente, garantizando la regla de oro (1 goroutine a la vez en la fusión).
type Recomendacion struct {
	CodigoConvocatoria string  // convocatoria recomendada
	RUCProveedor       string  // proveedor al que se le recomienda
	Proveedor          string  // razón social del proveedor (para el reporte legible)
	Categoria          string  // ACUERDO_MARCO dominante del proveedor
	ScoreContent       float64 // componente content-based ∈ [0.0, 1.0]
	ScoreCollab        float64 // componente collaborative ∈ [0.0, 1.0]
	ScoreFinal         float64 // 0.6×ScoreContent + 0.4×ScoreCollab
	MontoReferencial   float64 // monto referencial de la convocatoria, en soles
}
