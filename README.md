# Recomendador híbrido SEACE

Sistema concurrente en Go que recomienda convocatorias del estado peruano a proveedores PYME, combinando un modelo content-based (NLP + Jaccard) con uno collaborative (matriz proveedor × categoría ponderada por monto histórico). Procesa ~1.2 M registros y compara una versión secuencial monohilo contra una concurrente con Worker Pool, midiendo speedup.

## Arquitectura

Pipeline en dos etapas independientes:

1. **Preprocesamiento** (una sola corrida): lee los CSV originales, valida y limpia, replica para alcanzar el volumen objetivo, y persiste un `consolidado.csv` con esquema unificado.
2. **Recomendador**: carga `consolidado.csv` y ejecuta tres modelos — content-based, collaborative, fusión 60/40. Existe en dos versiones (secuencial y concurrente) que comparten el mismo algoritmo y se comparan por tiempo y memoria.

```
go/
├── shared/                  paquete común (structs + helpers puros)
│   ├── types.go             OrdenCompra, Convocatoria, Score*, Recomendacion
│   └── utils.go             Tokenizar, ParsearFecha, ValidarRUC, SimilitudJaccard
│
├── preprocesamiento/        ETL → genera datos_procesados/consolidado.csv
│   ├── lectura.go           parsea 51 CSV PERÚ COMPRAS + 8 CSV OSCE
│   ├── limpieza.go          filtros estado/monto/dedup, normalización
│   ├── replicacion.go       replicación 2-3× con sufijo -R<n>
│   └── main.go
│
├── secuencial/              recomendador monohilo (línea base)
│   ├── content_based.go     Jaccard inline sobre sets pre-construidos
│   ├── collaborative.go     matriz proveedor × categoría
│   ├── fusion.go            score = 0.6×content + 0.4×collab
│   └── main.go
│
├── concurrente/             recomendador con Worker Pool
│   ├── content_based.go     N goroutines + canales tareas/resultados
│   ├── collaborative.go     idéntico al secuencial (corre en paralelo)
│   ├── fusion.go            sync.Mutex + contador atómico (regla de oro)
│   └── main.go              fan-out con sync.WaitGroup
│
└── benchmark/               N corridas + media truncada + speedup + RSS
    └── main.go

simulacion.pml               modelo Promela del flujo concurrente
                             (verificado con Spin: 0 errores)
```

## Datasets

Dos fuentes públicas de la Plataforma Nacional de Datos Abiertos del Perú. **No se incluyen en el repo** (gitignored): hay que descargarlas y colocarlas en:

```
dataset/
├── PERUCOMPRAS/
│   └── ReportePCBienes<YYYYMM>.csv     # 51 archivos, 2022-01 → 2026-03
└── OSCE/
    └── CONOSCE_CONVOCATORIAS_CD<año>.csv   # 8 archivos, 2018 → 2025
```

Formato: separador `;`, codificación UTF-8.

| Fuente | Filas reales | Identificador open data |
|---|---|---|
| PERÚ COMPRAS | 464,302 | 30932ab9-2ee8-44d6-98c3-64628397ebc9 |
| OSCE | 49,601 | ad9b42ba-aa7f-4cc0-a7e4-10993aef4970 |

Tras la replicación: ~1.23 M registros consolidados.

## Requisitos

- Go 1.21+ (probado con 1.25.8)
- Solo stdlib + paquete `sync`. **Sin dependencias externas.**
- Linux/macOS/WSL2 (para captura de memoria pico, opcionalmente `/usr/bin/time -v`)

## Cómo correrlo

Todos los comandos asumen `cwd = go/`.

### 1. Preprocesamiento (una sola vez)

```bash
go run ./preprocesamiento/
```

Genera `go/datos_procesados/consolidado.csv` (~285 MB, 1.23 M filas). Tarda ~5 segundos.

### 2. Recomendador secuencial

```bash
go run ./secuencial/
```

Imprime el top 10 de matches y el tiempo del algoritmo. ~75 segundos sobre el dataset completo.

### 3. Recomendador concurrente

```bash
go run ./concurrente/
```

Mismo output que el secuencial, más el speedup contra el baseline declarado. ~12 segundos con `runtime.NumCPU()` workers (16 hilos en una máquina de 8 núcleos físicos).

### 4. Benchmark estadístico

```bash
# Compila los binarios y ejecuta 11 corridas por modo (~19 min)
go build -o bin/secuencial ./secuencial/
go build -o bin/concurrente ./concurrente/
go build -o bin/benchmark ./benchmark/
./bin/benchmark -n=11

# Smoke test rápido (~3 min)
./bin/benchmark -n=2 -nowarmup -nocompile
```

Salidas:

- Tabla comparativa con min/max/mediana/media simple/media truncada/desv. estándar/memoria pico
- Speedup calculado con media truncada (descarta 20 % superior e inferior)
- `go/benchmark/benchmark_resultados.csv` con las mediciones crudas para importar a Excel

Flags:

- `-n=N` corridas por modo (default 11)
- `-nocompile` reusa los binarios existentes en `go/bin/`
- `-nowarmup` salta la corrida de calentamiento de page cache

## Esquema del `consolidado.csv`

Wide-table de 12 columnas (separador `;`). Campos no aplicables a una fuente quedan vacíos:

| col | campo | PERU_COMPRAS | OSCE |
|---|---|---|---|
| 0 | fuente | `"PERU_COMPRAS"` | `"OSCE"` |
| 1 | clave_unica | OrdenElectronica | CodigoConvocatoria |
| 2 | ruc_proveedor | RUC_PROVEEDOR | — |
| 3 | proveedor | PROVEEDOR | — |
| 4 | ruc_entidad | RUC_ENTIDAD | entidad_ruc |
| 5 | entidad | ENTIDAD | entidad |
| 6 | categoria | ACUERDO_MARCO | — |
| 7 | descripcion | — | descripcion_item / descripcion_proceso |
| 8 | monto | TOTAL | montoreferencial |
| 9 | fecha | FECHA_FORMALIZACIÓN | fecha_convocatoria |
| 10 | departamento | — | departamento_item |
| 11 | estado_o_objeto | ESTADO_ORDEN_ELECTRÓNICA | objetocontractual |

## Algoritmo

Implementación simplificada del modelo híbrido de Biswas & Liu (2022, *Expert Systems with Applications*): ALS collaborative + DNN content-based + feature processor, fusionados en una capa `concatenate_2`.

1. **Content-based** (red N1 simplificada): tokenización con normalización (tildes, stopwords ES), similitud de Jaccard entre el perfil del proveedor (unión de tokens de sus AcuerdoMarco históricos) y los tokens de la descripción de cada convocatoria. Filtra scores < 0.05.
2. **Collaborative** (red N3 simplificada): matriz proveedor × ACUERDO_MARCO ponderada por TOTAL acumulado. Score base = `totalProveedor / maxTotal`. Penalización ×0.5 cuando el monto promedio del proveedor < `montoReferencial × 0.5`.
3. **Fusión**: `scoreFinal = 0.6 × content + 0.4 × collab`, mantiene scores < 0.05 truncados.

Optimizaciones clave:

- Tokens de proveedores y convocatorias se pre-construyen como `map[string]struct{}` una sola vez; el inner loop hace Jaccard inline iterando el set más pequeño contra el más grande, sin reasignaciones por par.
- Convocatorias replicadas (`-R1`, `-R2`, …) se deduplican por código base antes de los modelos: ~113 K filas → ~37 K convocatorias únicas a procesar.
- Filtrado por umbral en cada etapa para evitar materializar pares con score despreciable.

## Sincronización (versión concurrente)

Patrones aplicados:

- **Worker Pool** en `content-based`: N goroutines (`runtime.NumCPU()`) consumen tareas (un proveedor por tarea) de un canal y emiten scores a un canal de resultados con buffer alto. Sin estado mutable compartido en el inner loop.
- **Fan-out / fan-in** en `main`: dos goroutines (ContentWorker + CollabWorker) corren en paralelo, sincronizadas con `sync.WaitGroup`.
- **Sección crítica con regla de oro** en `fusion`: dos goroutines (una por modelo) escriben al mismo `map` protegido por `sync.Mutex`. Un contador `procesosEnCritica` (`atomic.Int32`) valida en runtime que ninguna llamada vea más de 1 goroutine simultánea adentro — espejo exacto del `assert(procesos_en_critica <= 1)` del modelo Promela en `simulacion.pml`.

## Resultados típicos

Sobre 1.23 M registros (i7 16 hilos / 8 cores físicos):

| Métrica | Secuencial | Concurrente |
|---|---|---|
| Tiempo del algoritmo | 75 s | 12 s |
| Memoria pico (RSS) | ~1.6 GB | ~1.3 GB |
| Recomendaciones generadas | 1,579,895 | 1,579,895 |
| Speedup (media truncada) | 1.0× (baseline) | **6.06×** |

El concurrente usa **menos memoria** que el secuencial porque procesa el resultado en streaming a través de canales, en vez de acumular todos los pares antes de filtrar.

## Verificación formal

`simulacion.pml` modela el flujo concurrente con cuatro procesos (`Producer`, `ContentWorker`, `CollabWorker`, `Fusion`), cuatro canales (`ch_content`, `ch_collab`, `content_scores`, `collab_scores`), un mutex `score_mutex` y la variable invariante `procesos_en_critica`. Verificado con Spin sobre 913,026 estados explorados, 7 assertions, **0 errores**. La estructura del código Go en `concurrente/` espeja directamente este modelo.

## Licencia de los datasets

Open Data Commons Attribution License (ODC-BY). Las atribuciones a PERÚ COMPRAS y OSCE corresponden a la Plataforma Nacional de Datos Abiertos del Perú.
