# Auditoría técnica del código — Recomendador híbrido SEACE

**Repositorio analizado**: `CC65-202601-SEACE` (recomendador concurrente de oportunidades SEACE para PYMES)
**Fecha del análisis**: 2026-05-11
**Modelo de IA utilizado**: Claude Opus 4.7 (1M context) — Anthropic
**Alcance del análisis**: 18 archivos Go, 4,038 líneas de código, 1 modelo Promela, 2 scripts Python

---

## 1. Prompt estructurado utilizado

```text
Eres un auditor de código senior con experiencia en sistemas concurrentes en Go,
seguridad de aplicaciones y patrones de diseño. Analiza el código del repositorio
CC65-202601-SEACE — un recomendador híbrido concurrente que procesa ~1.2M registros
del SEACE (Sistema Electrónico de Contrataciones del Estado peruano).

Para cada hallazgo, reporta:
  1. Categoría: {calidad de código, seguridad, concurrencia, performance,
                 mantenibilidad, testing, documentación, build/deploy}
  2. Severidad: {crítico, alto, medio, bajo, informativo}
  3. Ubicación: archivo:línea o módulo afectado
  4. Descripción del problema
  5. Impacto concreto (qué puede salir mal)
  6. Recomendación accionable (cómo arreglarlo)

Considera explícitamente:
  - Calidad: duplicación, naming, magic numbers, complejidad ciclomática,
    cohesión y acoplamiento.
  - Seguridad: input validation, path traversal, resource exhaustion,
    información sensible expuesta, command injection.
  - Concurrencia: race conditions, deadlocks, goroutine leaks, uso correcto
    de canales/mutex/atomic, regla de oro de exclusión mutua, propagación de
    cancelación (context.Context), cierre coordinado de canales.
  - Performance: complejidad asintótica, allocs en hot paths, falta de pooling,
    serialización innecesaria, oportunidades de batching.
  - Mantenibilidad: cobertura de tests, CI/CD, linting, documentación de API,
    consistencia de estilo.
  - Patrones de diseño: separación de responsabilidades, abstracciones leaky,
    over-engineering, YAGNI/KISS.

Estructura el reporte como un documento Markdown con: resumen ejecutivo,
metodología, hallazgos por categoría con severidad y ubicación, hallazgos
positivos, plan de remediación priorizado y conclusiones. No inventes
problemas: cada finding debe poder verificarse en el código fuente.
```

---

## 2. Resumen ejecutivo

Se analizaron **4,038 líneas de Go** distribuidas en 18 archivos a lo largo de 5 paquetes (`shared`, `preprocesamiento`, `secuencial`, `concurrente`, `benchmark`), más 1 modelo formal Promela (`simulacion2.pml`) y 2 scripts Python para graficación.

**Tabla resumen de hallazgos por categoría y severidad**:

| Categoría | Crítico | Alto | Medio | Bajo | Informativo |
|---|---|---|---|---|---|
| Calidad de código | 0 | 2 | 4 | 3 | 1 |
| Seguridad | 0 | 1 | 3 | 2 | 1 |
| Concurrencia | 0 | 1 | 3 | 2 | 2 |
| Performance | 0 | 0 | 2 | 2 | 1 |
| Mantenibilidad | 1 | 1 | 2 | 1 | 0 |
| Testing | **1** | 0 | 0 | 0 | 0 |
| Documentación | 0 | 1 | 1 | 1 | 0 |
| Build/Deploy | 0 | 1 | 1 | 1 | 0 |
| **TOTAL** | **2** | **7** | **16** | **12** | **5** |

**Top 5 GAPs prioritarios**:

1. **🔴 CRÍTICO** — Ausencia total de tests automatizados (0 archivos `_test.go`)
2. **🔴 CRÍTICO** — Sin pipeline CI/CD ni linting configurado (`go vet` manual)
3. **🟠 ALTO** — Duplicación masiva: `LeerConsolidado`/`MostrarTop10`/`ajustarCwd` repetidos en 4 archivos
4. **🟠 ALTO** — Errores ignorados silenciosamente con `_` en `strconv.ParseFloat` y `time.Parse` durante la lectura del CSV
5. **🟠 ALTO** — Sin `context.Context` para cancelación: imposible interrumpir limpiamente el algoritmo

**Top 5 fortalezas identificadas**:

1. ✅ Cero dependencias externas (solo stdlib + `sync`) — cumple política estricta
2. ✅ Worker Pool correctamente implementado con cierre coordinado de canales
3. ✅ Regla de oro de exclusión mutua verificada formalmente con Spin (0 errores sobre 913K estados)
4. ✅ Optimización del inner loop content-based con sets pre-construidos (evita allocs en 133M comparaciones)
5. ✅ Benchmark resiliente con escritura incremental + flag `-resume` (sobrevive crashes de WSL)

---

## 3. Metodología

El análisis combinó cuatro técnicas:

1. **Lectura estática del código fuente**: revisión manual de los 18 archivos Go, organizada por módulo.
2. **Inspección con `grep`/`find`**: búsqueda dirigida de antipatrones (errores ignorados, magic numbers, duplicación de funciones).
3. **Verificación con herramientas Go**: `go vet ./...` y `go build ./...` sobre todo el árbol.
4. **Cotejo con el modelo Promela**: comparación entre `simulacion2.pml` y la implementación Go correspondiente en `concurrente/`.

**Limitaciones del análisis**:
- No se ejecutó análisis dinámico (race detector con `go run -race`, profiling con `pprof`)
- No se aplicaron linters externos (`golangci-lint`, `staticcheck`) por no estar instalados
- No se verificó la corrección semántica del algoritmo (Jaccard, fusión 60/40) contra una implementación de referencia

---

## 4. Hallazgos por categoría

### 4.1. Calidad de código

#### [Q-01] 🟠 ALTO — Duplicación de funciones de E/S y orquestación

**Ubicación**: `go/secuencial/main.go`, `go/concurrente/main.go`, `go/preprocesamiento/main.go`, `go/benchmark/main.go`

**Descripción**: Las funciones `LeerConsolidado`, `MostrarTop10`, `ajustarCwd` y los helpers `formatearNumero` están duplicados literalmente entre paquetes. Cualquier corrección al parseo del CSV obliga a propagar el cambio en 4 lugares.

**Impacto**: Mantenibilidad reducida, riesgo de drift entre versiones. Si se corrige un bug de parseo en `secuencial/main.go` pero no en `concurrente/main.go`, los benchmarks reportarían números no comparables.

**Recomendación**:
- Mover `LeerConsolidado` y `MostrarTop10` al paquete `shared` (ya existe).
- Si esto no es viable porque cada `main` es un binario independiente, extraer un paquete `shared/io` y otro `shared/report`.

#### [Q-02] 🟠 ALTO — Errores silenciosamente descartados con `_`

**Ubicación**: `go/secuencial/main.go:128-129`, `go/concurrente/main.go:156-157`, `go/preprocesamiento/main.go`

```go
total, _ := strconv.ParseFloat(fila[8], 64)
fecha, _ := time.Parse("2006-01-02 15:04:05", fila[9])
```

**Descripción**: Si el campo `fila[8]` o `fila[9]` está malformado, el error se descarta y el `total`/`fecha` quedan en su valor cero. Esto **enmascara silenciosamente la corrupción de datos**: una fila con monto inválido se procesa como si tuviera `0.0`, sesgando todo el modelo collaborative.

**Impacto**: Resultados incorrectos sin detección. Un solo cambio de formato del SEACE (e.g., uso de coma decimal en vez de punto) corrompería todas las medidas sin lanzar un solo log.

**Recomendación**:
```go
total, err := strconv.ParseFloat(fila[8], 64)
if err != nil {
    log.Printf("[WARN] %s: monto inválido %q en línea %d", ruta, fila[8], linea)
    continue   // o descartar la fila
}
```

#### [Q-03] 🟡 MEDIO — Magic numbers sin justificación documentada

**Ubicación**: `go/secuencial/content_based.go:23`, `go/secuencial/fusion.go:17-21`, `go/secuencial/collaborative.go:19-20`

```go
const umbralContent = 0.05
const (
    pesoContent  = 0.6
    pesoCollab   = 0.4
    umbralFusion = 0.05
)
const factorPenalizado = 0.5
```

**Descripción**: Los pesos 0.6/0.4 vienen del paper Biswas — está documentado. Pero `umbralContent = 0.05`, `umbralFusion = 0.05` y `factorPenalizado = 0.5` son valores heurísticos sin justificación documentada en el código ni en el informe. ¿Por qué 0.05 y no 0.10? ¿Cómo afecta cambiar `factorPenalizado` al recall final?

**Impacto**: Sin trazabilidad de decisiones. Imposibilidad de hacer A/B testing controlado de hiperparámetros.

**Recomendación**: Mover a un struct `Config` (con valores default) y documentar en un comentario el rango exploratorio probado y por qué se eligió ese valor.

#### [Q-04] 🟡 MEDIO — Función `CalcularCollabScores` excede 80 líneas con varias responsabilidades

**Ubicación**: `go/secuencial/collaborative.go:54-132`

**Descripción**: La función mezcla:
1. Pre-cálculo de estadísticas por proveedor (líneas 57-79)
2. Deduplicación de convocatorias (líneas 82-98)
3. Producto cartesiano con scoring (líneas 106-130)

**Recomendación**: Extraer tres funciones puras: `estadisticasPorProveedor`, `dedupConvocatorias`, `productoCartesianoCollab`.

#### [Q-05] 🟡 MEDIO — Inconsistencia de idioma: identificadores en español, keywords/tipos en inglés

**Ubicación**: Todo el proyecto

**Descripción**: `func ConstruirPerfilesProveedores`, `var procesosEnCritica`, etc. mezclan español con tipos `time.Duration`, `sync.Mutex`. Es la convención aceptada en el proyecto, pero hace que el código sea menos legible para un revisor que no hable español.

**Impacto**: Bajo si el equipo es hispanohablante; alto si el proyecto se abre a contribuyentes externos.

**Recomendación**: Mantener la convención actual pero documentar en el README. O migrar a inglés (decisión irreversible una vez tomada).

#### [Q-06] 🟡 MEDIO — Helpers duplicados: `formatearNumero` y `stripSufijoR`

**Ubicación**:
- `formatearNumero`: `go/preprocesamiento/lectura.go:271`
- `stripSufijoR`: `go/secuencial/content_based.go:165`, `go/concurrente/content_based.go:198`

**Descripción**: Funciones puras pequeñas duplicadas entre paquetes.

**Recomendación**: Mover a `shared/utils.go`.

#### [Q-07] 🔵 BAJO — Nombres de variables muy abreviados en hot paths

**Ubicación**: `go/concurrente/content_based.go:130-166`

```go
go func(workerID int) {
    for t := range tareas {
        for cod, convSet := range convsSets {
            small, big := t.set, convSet
            // ...
            for tok := range small {
                if _, ok := big[tok]; ok {
                    inter++
                }
            }
```

**Descripción**: Nombres como `t`, `cod`, `tok`, `inter`, `big`, `small` son tan cortos que requieren contexto para entenderlos.

**Impacto**: Bajo (es código en un hot loop, brevity está justificada en parte).

**Recomendación**: Aceptable como está. Alternativa: comentario explicativo arriba del loop.

#### [Q-08] 🔵 BAJO — Comentarios en TODOs incompletos en archivos `shared/types.go` y `shared/utils.go`

**Ubicación**: `go/shared/types.go`, `go/shared/utils.go`

**Descripción**: Algunos comentarios mencionan funcionalidad que se implementó parcialmente (e.g., "validación módulo 11 del RUC como mejora opcional"). Estos TODOs implícitos no están trackeados.

**Recomendación**: Convertir a issues de GitHub o eliminar.

#### [Q-09] 🔵 BAJO — Imports en orden no estándar en `concurrente/main.go`

**Ubicación**: `go/concurrente/main.go:13-28`

**Descripción**: `goimports` reordenaría los imports en grupos (stdlib / external / internal). El proyecto no usa `goimports`.

**Recomendación**: Agregar `goimports` al pre-commit (parte del CI/CD pendiente).

#### [Q-10] ℹ️ INFORMATIVO — Uso correcto de `defer` para liberación de recursos

**Ubicación**: Todo el código

**Descripción**: Los `defer f.Close()` y `defer wg.Done()` están correctamente posicionados en todos los archivos. Buena práctica.

---

### 4.2. Seguridad

#### [S-01] 🟠 ALTO — Sin validación de path traversal ni límite de tamaño en CSV de entrada

**Ubicación**: `go/secuencial/main.go:94`, `go/concurrente/main.go:122`, `go/preprocesamiento/lectura.go:72`

```go
f, err := os.Open(ruta)
```

**Descripción**: La constante `rutaConsolidado = "../datos_procesados/consolidado.csv"` es relativa y no se valida que el archivo abierto realmente sea un CSV ni que su tamaño esté acotado. Un atacante con acceso al filesystem podría:
1. Reemplazar el archivo con un symlink a `/etc/passwd`
2. Crear un CSV de 50 GB que agota la memoria al cargarlo en memoria (`make([]shared.OrdenCompra, 0, 1_200_000)` solo es una hint inicial)

**Impacto**: Resource exhaustion. En el contexto del proyecto académico es bajo riesgo; en producción sería alto.

**Recomendación**:
- Validar con `filepath.Clean` y verificar que el path resultante esté dentro del directorio permitido
- Usar `io.LimitReader` con un tope de tamaño (e.g., 1 GB)
- Verificar con `os.Lstat` que no sea un symlink

#### [S-02] 🟡 MEDIO — `LazyQuotes = true` enmascara corrupción de datos

**Ubicación**: `go/preprocesamiento/lectura.go:80`, `go/secuencial/main.go:102`, `go/concurrente/main.go:130`

```go
reader.LazyQuotes = true
```

**Descripción**: `LazyQuotes` permite parsear filas con comillas mal cerradas o caracteres especiales sin error. Esto **es necesario** para los datos reales del SEACE (que tienen URLs con comillas), pero también significa que **no se detecta corrupción genuina**: un campo cortado a la mitad por una comilla rota se concatena con el siguiente.

**Impacto**: Datos silenciosamente corruptos. Combinado con [Q-02] amplifica el problema.

**Recomendación**: Comparar contra un golden file de salida esperada, o añadir checksums de validación post-parseo (e.g., total de filas en la fuente vs filas parseadas).

#### [S-03] 🟡 MEDIO — Sin sanitización en `exec.Command` del benchmark

**Ubicación**: `go/benchmark/secuencial/main.go:240`, `go/benchmark/concurrente/main.go:253`

```go
cmd = exec.Command("/usr/bin/time", "-v", ruta)
```

**Descripción**: La variable `ruta` proviene de una constante (`RUTA_BINARIO = "./bin/secuencial"`), no de input externo, así que **no hay command injection real**. PERO, si en el futuro se acepta `-binario=<ruta>` por flag, sin sanitización podría inyectarse `; rm -rf /`.

**Impacto**: Bajo (no es input de usuario hoy); alto si se evoluciona el código.

**Recomendación**: Validar que `ruta` empiece con `./bin/` o sea un path absoluto a una whitelist; nunca interpolar strings de usuario en el argv.

#### [S-04] 🟡 MEDIO — Sin timeout en `cmd.Run()`: posible hang infinito

**Ubicación**: `go/benchmark/*/main.go`

```go
err := cmd.Run()
```

**Descripción**: Si el binario `secuencial` o `concurrente` se cuelga (por bug, presión de memoria, deadlock no detectado), `cmd.Run()` espera indefinidamente. El benchmark de 100 corridas podría quedarse colgado en la corrida 47.

**Impacto**: Pérdida de tiempo del usuario. Ya pasó una vez (crash de WSL).

**Recomendación**: Usar `exec.CommandContext` con `context.WithTimeout(ctx, 5*time.Minute)`.

#### [S-05] 🔵 BAJO — Permisos de archivos `0o755`/`0o644` no documentados

**Ubicación**: `go/preprocesamiento/main.go:106`, `go/benchmark/secuencial/main.go:95`

```go
os.MkdirAll("../bin", 0o755)
csvFile, err = os.OpenFile(RUTA_CSV_CRUDO, os.O_APPEND|os.O_WRONLY, 0o644)
```

**Descripción**: Permisos sensatos pero no documentados. ¿Por qué `0o755` y no `0o750`?

**Recomendación**: Documentar el threat model en un comentario.

#### [S-06] 🔵 BAJO — No se firma el binario distribuido

**Ubicación**: Build process

**Descripción**: Si se distribuye el binario a un usuario final, no hay forma de verificar integridad.

**Recomendación**: Si aplica, firmar con `gpg` o adjuntar `sha256sum`.

#### [S-07] ℹ️ INFORMATIVO — Sin información sensible expuesta

Verificado: no hay credenciales, API keys, tokens, ni endpoints internos hardcoded en el código. Los archivos `.env*` no existen. ✅

---

### 4.3. Patrones de concurrencia

#### [C-01] 🟠 ALTO — Sin `context.Context` para cancelación coordinada

**Ubicación**: `go/concurrente/content_based.go:95`, `go/concurrente/main.go:84-95`

**Descripción**: Ninguna función concurrente acepta `context.Context`. Una vez lanzado el Worker Pool, no hay forma de cancelarlo limpiamente (e.g., si el usuario presiona Ctrl+C, los workers terminan abruptamente y los canales pueden quedar en estado inconsistente).

**Impacto**:
- Imposibilidad de cancelación cooperativa
- Goroutine leaks si el llamador abandona el resultado
- No se puede implementar timeout sin matar el proceso entero

**Recomendación**:
```go
func CalcularContentScoresConcurrente(
    ctx context.Context,
    perfiles, tokensConv map[string][]string,
    numWorkers int,
) []shared.ScoreContent {
    // ...
    for t := range tareas {
        select {
        case <-ctx.Done():
            return
        default:
        }
        // ...procesar...
    }
}
```

#### [C-02] 🟡 MEDIO — `procesosEnCritica` con `atomic.AddInt32` es redundante con `sync.Mutex`

**Ubicación**: `go/concurrente/fusion.go:39, 51, 63`

**Descripción**: El contador atómico está DENTRO del bloque protegido por mutex. Como `mu.Lock()` garantiza exclusión mutua, el `atomic.AddInt32` es funcionalmente equivalente a `procesosEnCritica++` (sin atomic). El atomic solo aporta valor si el contador se leyera FUERA del mutex (e.g., desde otra goroutine de monitoreo).

**Impacto**: Confunde al lector. Sugiere que hay paralelismo donde no lo hay.

**Recomendación**: Dos opciones:
1. Quitar `atomic.*` y usar `int` normal (el mutex ya protege).
2. Documentar que el atomic es intencional "para servir como invariante observable desde otras goroutines" (es lo que dice el comentario actual, pero la práctica no lo aprovecha).

#### [C-03] 🟡 MEDIO — Buffer del canal `resultados` heurístico (`numWorkers * 1024`)

**Ubicación**: `go/concurrente/content_based.go:124`

```go
resultados := make(chan shared.ScoreContent, numWorkers*1024)
```

**Descripción**: Con `numWorkers=24`, el buffer es 24,576 entradas. ¿De dónde sale el 1024? No hay justificación documentada. Si el threshold filtrara solo 1% de scores en vez de 70%, el buffer se desbordaría más rápido.

**Impacto**: Performance no es óptima pero no es incorrecta — los workers se bloquean si el buffer se llena.

**Recomendación**: Documentar el cálculo o convertir en parámetro tunable.

#### [C-04] 🟡 MEDIO — Goroutine de cierre puede leak si `wg.Wait()` no retorna

**Ubicación**: `go/concurrente/content_based.go:178-181`

```go
go func() {
    wg.Wait()
    close(resultados)
}()
```

**Descripción**: Si por alguna razón un worker panics y no llama a `wg.Done()`, la goroutine de cierre queda bloqueada para siempre, y el canal `resultados` nunca se cierra → el consumidor también bloquea para siempre. **Deadlock**.

**Impacto**: Bajo en la práctica (los workers no contienen código que pueda panic-ear, y los `defer wg.Done()` están bien posicionados). Pero es defensivo.

**Recomendación**:
```go
go func() {
    defer func() {
        if r := recover(); r != nil {
            log.Printf("worker panic recovered: %v", r)
        }
    }()
    for t := range tareas {
        // ...
    }
}()
```

#### [C-05] 🔵 BAJO — Worker Pool no escala dinámicamente

**Ubicación**: `go/concurrente/content_based.go:127-167`

**Descripción**: Si solo hay 5 proveedores y 24 workers, 19 workers se crean para nada (consume goroutines + canales).

**Impacto**: Despreciable para los volúmenes reales (3,525 proveedores).

**Recomendación**: `numWorkers = min(numWorkers, len(perfiles))`.

#### [C-06] 🔵 BAJO — Sin backpressure del consumidor al productor

**Ubicación**: `go/concurrente/content_based.go:170-175`

**Descripción**: El productor llena `tareas` sin esperar señal del consumidor. Como `tareas` tiene buffer `numWorkers*4 = 96`, el productor puede adelantarse. Aceptable, pero si el dataset crece 10× el buffer fijo sería insuficiente.

**Recomendación**: Si se procesa >100M proveedores, evaluar `chan tarea` sin buffer o con `numWorkers*16`.

#### [C-07] ℹ️ INFORMATIVO — Regla de oro verificada formalmente con Spin

**Ubicación**: `simulacion2.pml`

**Descripción**: El modelo Promela verifica `assert(procesos_en_critica <= 1)` sobre todos los estados alcanzables. Excelente práctica.

#### [C-08] ℹ️ INFORMATIVO — Cierre coordinado de canales correctamente implementado

**Ubicación**: `go/concurrente/content_based.go:170-181`

**Descripción**: Patrón `producer closes; sync.WaitGroup + closer goroutine closes results` está bien aplicado. No hay riesgo de "panic on closed channel" porque cada canal tiene un único cerrador.

---

### 4.4. Performance

#### [P-01] 🟡 MEDIO — Sin profiling con `pprof`

**Ubicación**: Todo el proyecto

**Descripción**: No se ha hecho profile CPU/memory para identificar bottlenecks reales. El análisis del punto de inflexión muestra qué workers usar, pero no QUÉ función dentro del worker es lenta.

**Recomendación**:
```go
import _ "net/http/pprof"
go func() { http.ListenAndServe("localhost:6060", nil) }()
// luego: go tool pprof http://localhost:6060/debug/pprof/profile
```

#### [P-02] 🟡 MEDIO — Sort final O(N log N) sobre 1.5M recomendaciones

**Ubicación**: `go/secuencial/fusion.go:61`, `go/concurrente/fusion.go:112`

```go
sort.Slice(recs, func(i, j int) bool {
    return recs[i].ScoreFinal > recs[j].ScoreFinal
})
```

**Descripción**: Ordenar 1.58M elementos para mostrar solo el top 10 desperdicia O(N log N). Una heap de tamaño 10 daría O(N log 10).

**Impacto**: ~3-4 segundos de fusión podrían bajar a <1 s si el use case principal es mostrar top-K.

**Recomendación**: Usar `container/heap` con cap=10 si solo se reportan los top.

#### [P-03] 🔵 BAJO — Sin pooling para `[]byte` en CSV writes

**Ubicación**: `go/benchmark/*/main.go`, `go/preprocesamiento/main.go`

**Descripción**: Cada `csvWriter.Write([]string{...})` aloca strings. Con 1.2M filas y 11 columnas son 13.2M allocs.

**Impacto**: Despreciable comparado con la lectura.

**Recomendación**: `sync.Pool` para reutilizar slices si el bottleneck se mueve a I/O.

#### [P-04] 🔵 BAJO — Re-leer CSV completo para cada corrida del benchmark

**Ubicación**: Diseño del benchmark

**Descripción**: Cada corrida del binario re-lee `consolidado.csv` desde cero (~3s de los 13s totales). 100 corridas × 3s = 300s = 5 min "perdidos" en E/S.

**Impacto**: Tiempo del benchmark, no del algoritmo.

**Recomendación**: Aceptable porque el cronómetro mide solo el algoritmo. Pero si se quiere acelerar el benchmark, podría compartirse el CSV cargado vía gRPC o pipe.

#### [P-05] ℹ️ INFORMATIVO — Optimización exitosa del inner loop Jaccard

**Ubicación**: `go/concurrente/content_based.go:140-150`

**Descripción**: Pre-construir `map[string]struct{}` una vez (en vez de hacerlo dentro de `shared.SimilitudJaccard` por cada par) ahorra ~60 segundos sobre 133M comparaciones. Decisión bien tomada.

---

### 4.5. Mantenibilidad

#### [M-01] 🔴 CRÍTICO — Sin pipeline CI/CD

**Ubicación**: No existe `.github/workflows/`, `.gitlab-ci.yml`, etc.

**Descripción**: Nada valida automáticamente que el código compile, los tests pasen (no hay tests, ver [T-01]) o que `go vet` no reporte issues. Cada push depende de que el desarrollador haya corrido todo manualmente.

**Impacto**: Regresiones silenciosas. El próximo merge puede romper la build sin que nadie se entere.

**Recomendación**: Configurar GitHub Actions con un workflow mínimo:
```yaml
name: CI
on: [push, pull_request]
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '1.25' }
      - run: go vet ./...
      - run: go build ./...
      - run: go test ./...
```

#### [M-02] 🟠 ALTO — Sin linter configurado (`golangci-lint`, `staticcheck`)

**Ubicación**: No existe `.golangci.yml`

**Descripción**: `go vet` es básico. Herramientas como `golangci-lint` detectan ~50 categorías de problemas (unused, shadowed, cyclomatic complexity, etc.).

**Recomendación**: Agregar `.golangci.yml`:
```yaml
linters:
  enable:
    - gofmt
    - govet
    - errcheck
    - staticcheck
    - unused
    - gocyclo
    - misspell
```

#### [M-03] 🟡 MEDIO — Código duplicado entre `secuencial/` y `concurrente/`

**Ubicación**: Ver [Q-01]

**Descripción**: Es duplicación intencional para mantener los dos modos "puros" pero crea overhead de mantenimiento.

#### [M-04] 🟡 MEDIO — Múltiples `main()` packages en subcarpetas

**Ubicación**: `go/secuencial/`, `go/concurrente/`, `go/preprocesamiento/`, `go/benchmark/`, `go/benchmark/secuencial/`, `go/benchmark/concurrente/`, `go/benchmark/punto_inflexion/`

**Descripción**: 7 binarios distintos en un mismo módulo es inusual. Cada `main` tiene su propia `func ajustarCwd` y constantes.

**Recomendación**: Consolidar en un solo binario con subcomandos (e.g., `seace-cli benchmark --modo=secuencial`).

#### [M-05] 🔵 BAJO — `go.mod` sin versionado semántico del módulo

**Ubicación**: `go/go.mod`

```
module seace
go 1.25.8
```

**Descripción**: El módulo se llama `seace` sin path completo (`github.com/...`). Es válido para uso interno pero impide `go get` desde un proyecto externo.

**Recomendación**: Cambiar a `module github.com/NathaNN73/CC65-202601-SEACE/go`.

---

### 4.6. Testing

#### [T-01] 🔴 CRÍTICO — **CERO tests automatizados** en todo el proyecto

**Ubicación**: No existe ningún archivo `*_test.go`

**Descripción**: El proyecto tiene 4,038 LOC implementando:
- Algoritmo de Jaccard
- Worker Pool con 16 workers
- Sección crítica con regla de oro
- Parser CSV
- Replicación con sufijos
- Benchmark con media truncada

**Nada de esto está cubierto por tests automatizados.** Solo el modelo Promela verifica la regla de oro, pero no la implementación Go correspondiente.

**Impacto**: Severísimo.
- Cualquier refactor puede romper sutilmente el algoritmo sin que nadie se entere
- La media truncada con valores extremos (n=2, n=11, n=100) no se verifica
- `stripSufijoR` con edge cases (string vacío, sin sufijo, sufijo no numérico) no se prueba

**Recomendación inmediata** (mínimo): tests unitarios para:
1. `shared.SimilitudJaccard` (5 casos: vacíos, idénticos, disjuntos, parcial, dups)
2. `shared.NormalizarTexto` (tildes, mayúsculas, símbolos)
3. `shared.ValidarRUC` (válidos, inválidos, edge cases)
4. `secuencial.stripSufijoR` (con y sin sufijo)
5. `benchmark.mediaTruncada` con n=1, n=2, n=5 (verifica que el corte funciona)

Ejemplo:
```go
// shared/utils_test.go
func TestSimilitudJaccard(t *testing.T) {
    cases := []struct {
        a, b []string
        want float64
    }{
        {nil, nil, 0.0},
        {[]string{"a"}, []string{"a"}, 1.0},
        {[]string{"a"}, []string{"b"}, 0.0},
        {[]string{"a", "b"}, []string{"a", "c"}, 1.0 / 3.0},
    }
    for _, c := range cases {
        if got := SimilitudJaccard(c.a, c.b); math.Abs(got-c.want) > 1e-9 {
            t.Errorf("SimilitudJaccard(%v, %v) = %v, quería %v", c.a, c.b, got, c.want)
        }
    }
}
```

---

### 4.7. Documentación

#### [D-01] 🟠 ALTO — README.md prácticamente vacío

**Ubicación**: `README.md`

```
"CC65-202601-SEACE"
```

**Descripción**: Una sola línea. No explica qué hace el proyecto, cómo correrlo, ni dónde están los binarios.

**Impacto**: Imposibilidad de onboarding sin ayuda de un integrante del equipo.

**Recomendación**: README con secciones:
- Qué hace el proyecto
- Arquitectura (link al `simulacion2.pml`)
- Cómo correrlo (3 comandos)
- Dónde están los outputs
- Cómo correr los tests (cuando existan)

#### [D-02] 🟡 MEDIO — Sin godoc en funciones exportadas críticas

**Ubicación**: `go/shared/types.go`, varios

**Descripción**: Los structs `OrdenCompra`, `Convocatoria`, etc. tienen comentarios decentes, pero algunas funciones exportadas como `LeerConsolidado`, `FusionarScores` no siguen la convención `// FuncName ...` que godoc requiere para mostrar bien en el index.

**Recomendación**: Audit con `go doc -all ./...` y agregar comentarios donde falten.

#### [D-03] 🔵 BAJO — Diagrama de arquitectura no incluido

**Ubicación**: No existe

**Descripción**: La arquitectura está descrita en texto en varios lugares (informe, comentarios), pero no hay un diagrama visual (e.g., en `docs/architecture.png`).

**Recomendación**: Agregar diagrama generado con Mermaid o Graphviz, embebido en el README.

---

### 4.8. Build y Deploy

#### [B-01] 🟠 ALTO — Binarios compilados no verificables (sin checksums ni firma)

**Ubicación**: `go/bin/`

**Descripción**: Si alguien distribuye estos binarios sin recompilar, no hay forma de verificar que correspondan al código del repo.

**Recomendación**: En CI, generar y publicar `sha256sum`.

#### [B-02] 🟡 MEDIO — Sin Dockerfile

**Ubicación**: No existe

**Descripción**: Reproducir el ambiente de ejecución requiere instalar Go 1.25, configurar WSL, etc.

**Recomendación**: Agregar `Dockerfile` mínimo:
```dockerfile
FROM golang:1.25-alpine AS build
WORKDIR /app
COPY go/ ./
RUN go build -o /bin/recomendador ./concurrente/

FROM alpine:3.20
COPY --from=build /bin/recomendador /usr/local/bin/
ENTRYPOINT ["recomendador"]
```

#### [B-03] 🔵 BAJO — Sin Makefile para automatizar tareas comunes

**Ubicación**: No existe

**Recomendación**: `Makefile` con `make build`, `make test`, `make bench`, `make clean`.

---

## 5. Hallazgos positivos

A pesar de los GAPs identificados, el proyecto demuestra varias **decisiones técnicas correctas** que merecen reconocimiento:

| # | Aspecto | Evidencia |
|---|---|---|
| 1 | **Política estricta de dependencias** | `go.mod` solo declara `module seace, go 1.25.8`. Cero deps externas, fácil auditoría de supply chain. |
| 2 | **Verificación formal del algoritmo concurrente** | Modelo Promela en `simulacion2.pml` verificado con Spin: 0 errores, ~900K estados explorados. |
| 3 | **Worker Pool idiomáticamente correcto** | Patrón productor + N workers + closer + WaitGroup en `concurrente/content_based.go` es textbook Go. |
| 4 | **Sección crítica acotada y documentada** | El mutex en `fusion.go` solo cubre 4 líneas, no toda la función. Minimiza contención. |
| 5 | **Optimización de allocs en hot path** | Pre-construir sets como `map[string]struct{}` evita 266M allocs (2 por cada uno de 133M pares Jaccard). |
| 6 | **Benchmark resiliente** | Escritura incremental al CSV + flag `-resume` sobrevive crashes de WSL/SO. Aprendido de un crash real. |
| 7 | **Comparación justa secuencial vs concurrente** | Ambos modos miden solo el algoritmo (parsean "Tiempo del algoritmo:" del output), no la E/S. |
| 8 | **Análisis empírico del punto de inflexión** | 12 configuraciones × 3 corridas identificaron el óptimo en 24 workers; la decisión del default está respaldada por datos. |
| 9 | **Cumplimiento literal de requisitos** | "100 corridas en archivos separados, primero seq luego conc" — se respeta exactamente. |
| 10 | **Métricas amplias del benchmark** | Tiempo, CPU%, RSS, user/sys time, voluntary/involuntary context switches, page faults. Más completo de lo mínimo. |

---

## 6. Plan de remediación priorizado

Orden de ataque sugerido (de mayor impacto/menor esfuerzo a menor impacto/mayor esfuerzo):

### Sprint 0 — Quick wins (1-2 horas)

1. **[D-01]** Escribir `README.md` decente con quickstart
2. **[Q-02]** Reemplazar `_` por logueo explícito en `strconv.ParseFloat` / `time.Parse`
3. **[Q-08]** Convertir TODOs implícitos en issues de GitHub
4. **[C-02]** Documentar (o eliminar) el contador atómico en `fusion.go`

### Sprint 1 — Testing & CI (4-6 horas)

5. **[T-01]** Tests unitarios mínimos para `shared/utils.go` y los helpers críticos
6. **[M-01]** GitHub Actions con `go vet`, `go build`, `go test`
7. **[M-02]** Configurar `golangci-lint` con reglas standard

### Sprint 2 — Calidad estructural (6-8 horas)

8. **[Q-01]** Mover funciones duplicadas a `shared/`
9. **[Q-06]** Centralizar `formatearNumero`, `stripSufijoR` en `shared/utils.go`
10. **[C-01]** Introducir `context.Context` en las funciones concurrentes
11. **[S-04]** Agregar timeout con `exec.CommandContext` al benchmark

### Sprint 3 — Performance & seguridad (4-6 horas)

12. **[P-02]** Sustituir sort por heap si solo se reporta top-K
13. **[S-01]** Validar paths y tamaños de archivos de input
14. **[P-01]** Integrar `pprof` para profiling on-demand
15. **[S-02]** Cross-check del recuento de filas parseadas vs filas en el archivo

### Backlog (cuando sea prioridad)

- Dockerfile + Makefile
- Diagramas de arquitectura
- Migración a estructura de subcomandos (un solo binario con CLI)
- Versionado semántico del módulo
- A/B testing automatizado de hiperparámetros

---

## 7. Conclusiones

El proyecto **CC65-202601-SEACE** implementa correctamente un recomendador híbrido concurrente con métricas de performance verificables, una sección crítica modelada formalmente y un benchmark estadísticamente riguroso. Las **decisiones de diseño concurrente son sólidas** (Worker Pool, fan-out con WaitGroup, Mutex acotado en fusión) y están respaldadas por verificación formal con Spin.

Sin embargo, el código presenta **dos brechas críticas que limitan su viabilidad fuera de un contexto académico**:

1. **Ausencia total de tests automatizados** ([T-01]) — convierte cualquier refactor futuro en un riesgo no controlado. El primer commit prioritario debería ser introducir tests para los helpers de `shared/`.

2. **Falta de pipeline CI/CD y linting** ([M-01], [M-02]) — un push directo a `main` puede introducir regresiones sin que nadie las detecte. GitHub Actions con `go vet + go test + golangci-lint` resolvería ambos puntos en <1 hora.

A nivel de calidad de código, los principales debes son:
- Duplicación de funciones de orquestación entre los 4 packages `main` ([Q-01], [Q-06])
- Errores silenciosamente descartados en parsing ([Q-02])
- Magic numbers sin trazabilidad ([Q-03])

En seguridad, los hallazgos son de severidad media o baja, **adecuados al contexto académico** del proyecto pero que requerirían fortalecimiento antes de cualquier despliegue a producción ([S-01] validación de paths, [S-04] timeouts en exec).

Las **fortalezas del proyecto compensan parcialmente las brechas**: la verificación formal con Promela, la política de cero dependencias externas, el análisis empírico del punto de inflexión, la implementación correcta del Worker Pool y el benchmark resiliente reflejan **un trabajo técnicamente competente y bien fundamentado**, que con la inversión incremental sugerida en el plan de remediación puede madurarse a un nivel de producción.

**Veredicto final**: arquitectura concurrente sólida, ejecución técnica correcta, **gaps de proceso (testing, CI/CD, linting) que deben cerrarse antes de cualquier evolución del código**.

---

*Reporte generado mediante análisis estático con asistencia de Claude Opus 4.7 (Anthropic). El prompt utilizado, la metodología y todos los hallazgos referenciados pueden auditarse en este mismo repositorio.*
