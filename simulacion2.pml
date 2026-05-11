/* ============================================================
   Modelado en Promela 2 — Recomendador híbrido CONCURRENTE
   SEACE (Matcher de Contrataciones del Estado)
   ============================================================
   Este modelo es el ESPEJO de la implementación Go real en:
     go/concurrente/main.go
     go/concurrente/content_based.go
     go/concurrente/fusion.go

   Diferencias clave vs simulacion.pml original:
   ============================================================
   1. Worker Pool: N workers (no 1) consumiendo de un canal
      compartido `tareas`. Espejo de Go:
         for w := 0; w < numWorkers; w++ { go func() { ... }() }

   2. Cierre coordinado del canal: los workers terminan cuando
      el canal está CERRADO Y VACÍO. Modelo con flag bool:
         tareas_cerrado = true   (espejo de close(tareas))
         guard: empty(tareas) && tareas_cerrado

   3. WaitGroup simulado con contadores atómicos:
         wg_workers = workers del pool aún activos
         wg_fanout  = goroutines del fan-out (content+collab)

   4. Fan-out de 2 modelos: ContentPool y CollabWorker corren
      EN PARALELO (espejo de go func() ... go func() ... wg.Wait()).

   5. Fusión con DOS escritores compitiendo por el MISMO map:
      FusionContent y FusionCollab acceden a score_final_sum
      protegido por score_mutex (REGLA DE ORO).

   REGLA DE ORO VERIFICADA: exclusión mutua sobre score_final_sum
   mediante assert(procesos_en_critica <= 1) DENTRO del lock.
   ============================================================ */

#define N_TAREAS  3   /* proveedores a procesar (en Go: ~3,525) */
#define N_WORKERS 2   /* tamaño del Worker Pool (en Go: 24) */
#define CHAN_CAP  3

mtype = { FREE, BUSY };
mtype score_mutex = FREE;

/* ===== Canales (espejo de los canales tareas/resultados de Go) ===== */
chan tareas         = [CHAN_CAP] of { int };
chan content_scores = [CHAN_CAP] of { int };
chan collab_scores  = [CHAN_CAP] of { int };

/* ===== Flags de "canal cerrado" — Promela no tiene close() nativo =====
   Espejo del idioma Go: close(canal) + for x := range canal */
bool tareas_cerrado         = false;
bool content_scores_cerrado = false;
bool collab_scores_cerrado  = false;

/* ===== Contadores tipo sync.WaitGroup =====
   wg_workers cuenta workers del pool activos
   wg_fanout  cuenta goroutines del fan-out (content-pool + collab) */
int wg_workers = 0;
int wg_fanout  = 0;

/* ===== Contadores de monitoreo (validados en init) ===== */
int procesadas_content = 0;
int procesadas_collab  = 0;
int fusionadas         = 0;
int score_final_sum    = 0;

/* ===== Variable de la REGLA DE ORO =====
   Espejo del atomic.Int32 procesosEnCritica en concurrente/fusion.go */
int procesos_en_critica = 0;


/* ===== Primitivas de mutex con verificación de la regla de oro ===== */
inline lock() {
    atomic {
        score_mutex == FREE ->
        score_mutex = BUSY;
        procesos_en_critica++;
        assert(procesos_en_critica <= 1)   /* REGLA DE ORO */
    }
}

inline unlock() {
    atomic {
        procesos_en_critica--;
        score_mutex = FREE
    }
}


/* ====================================================================
   PRODUCTOR del Worker Pool (espejo de la goroutine de content_based.go
   líneas 170-175):
       go func() {
           for ruc, s := range perfilesSets {
               tareas <- tarea{ruc: ruc, set: s}
           }
           close(tareas)
       }()
   ==================================================================== */
proctype Productor() {
    int i = 0;
    do
    :: (i < N_TAREAS) ->
        tareas ! i;
        i++
    :: (i >= N_TAREAS) -> break
    od;
    /* close(tareas) en Go */
    tareas_cerrado = true
}


/* ====================================================================
   ContentWorker — uno de los N workers del Pool
   (espejo de content_based.go líneas 130-166):
       go func(workerID int) {
           defer wg.Done()
           for t := range tareas {
               // ... jaccard inline ...
               resultados <- shared.ScoreContent{...}
           }
       }(w)
   ==================================================================== */
proctype ContentWorker(int id) {
    int conv_id;
    int score_c;

    do
    :: tareas ? conv_id ->
        /* receive como guard: atómico, evita race entre workers */
        if
        :: score_c = 30
        :: score_c = 50
        :: score_c = 70
        fi;
        content_scores ! score_c;
        procesadas_content++
    :: tareas_cerrado && len(tareas) == 0 ->
        /* Canal cerrado y vacío → sale del "for range" */
        break
    od;
    /* defer wg.Done() */
    wg_workers--
}


/* ====================================================================
   CerradorContent — espejo de la goroutine de cierre en content_based.go
   líneas 178-181:
       go func() {
           wg.Wait()                  // espera a todos los workers
           close(resultados)          // cierra la cinta de salida
       }()
   Forma parte del fan-out junto a CollabWorker.
   ==================================================================== */
proctype CerradorContent() {
    /* wg.Wait() — bloquea hasta que todos los workers cierren */
    wg_workers == 0 ->
    content_scores_cerrado = true;
    /* wg.Done() del WaitGroup del fan-out */
    wg_fanout--
}


/* ====================================================================
   CollabWorker — corre EN PARALELO al pool de content (fan-out).
   (espejo de la 2da goroutine en concurrente/main.go líneas 90-95):
       go func() {
           defer wg.Done()
           collabScores = CalcularCollabScores(matrizCollab, convocatorias)
       }()
   En Go internamente es secuencial; acá lo modelamos enviando
   un score por tarea.
   ==================================================================== */
proctype CollabWorker() {
    int i = 0;
    int score_k;

    do
    :: (i < N_TAREAS) ->
        if
        :: score_k = 20
        :: score_k = 40
        :: score_k = 60
        fi;
        collab_scores ! score_k;
        procesadas_collab++;
        i++
    :: (i >= N_TAREAS) -> break
    od;
    collab_scores_cerrado = true;
    /* wg.Done() del fan-out */
    wg_fanout--
}


/* ====================================================================
   FusionContent — UNO DE LOS DOS escritores del map compartido
   (espejo de concurrente/fusion.go líneas 45-66):
       go func() {
           defer wg.Done()
           for _, s := range content {
               mu.Lock()
               atomic.AddInt32(&procesosEnCritica, 1)
               assert(procesosEnCritica <= 1)
               pares[k].content = s.Score
               atomic.AddInt32(&procesosEnCritica, -1)
               mu.Unlock()
           }
       }()
   ==================================================================== */
proctype FusionContent() {
    int score_c;

    do
    :: content_scores ? score_c ->
        /* SECCION CRITICA — protegida por la regla de oro */
        lock();
        score_final_sum = score_final_sum + (score_c * 6) / 10;  /* 60% content */
        unlock()
    :: content_scores_cerrado && len(content_scores) == 0 ->
        break
    od
}


/* ====================================================================
   FusionCollab — el OTRO escritor del map compartido
   (espejo de concurrente/fusion.go líneas 69-90).
   COMPITE con FusionContent por score_mutex; la regla de oro
   debe garantizar que máximo 1 esté adentro a la vez.
   ==================================================================== */
proctype FusionCollab() {
    int score_k;

    do
    :: collab_scores ? score_k ->
        /* SECCION CRITICA — protegida por la regla de oro */
        lock();
        score_final_sum = score_final_sum + (score_k * 4) / 10;  /* 40% collab */
        fusionadas++;
        unlock()
    :: collab_scores_cerrado && len(collab_scores) == 0 ->
        break
    od
}


/* ====================================================================
   init: orquestador principal
   Lanza el árbol completo de procesos (espejo de main.go).
   ==================================================================== */
init {
    int i;

    atomic {
        /* 1. Productor del Worker Pool */
        run Productor();

        /* 2. Worker Pool: N goroutines consumiendo de `tareas` */
        i = 0;
        do
        :: (i < N_WORKERS) ->
            wg_workers++;
            run ContentWorker(i);
            i++
        :: (i >= N_WORKERS) -> break
        od;

        /* 3. CerradorContent: hace wg.Wait() del pool y close(content_scores) */
        wg_fanout++;
        run CerradorContent();

        /* 4. CollabWorker: corre EN PARALELO al pool de content */
        wg_fanout++;
        run CollabWorker();

        /* 5. Fusión: dos goroutines escritoras compitiendo por score_mutex */
        run FusionContent();
        run FusionCollab()
    }

    /* Esperar a que todos los hijos terminen (init queda solo) */
    (_nr_pr == 1);

    /* ===== INVARIANTES FINALES ===== */

    /* Todas las tareas se procesaron */
    assert(procesadas_content == N_TAREAS);
    assert(procesadas_collab  == N_TAREAS);

    /* La fusión completó exactamente N_TAREAS items */
    assert(fusionadas == N_TAREAS);

    /* No hay workers ni goroutines colgadas */
    assert(wg_workers == 0);
    assert(wg_fanout  == 0);

    /* El score acumulado tiene un valor coherente */
    assert(score_final_sum >= 0);

    /* La regla de oro al final: mutex libre, contador en 0 */
    assert(score_mutex == FREE);
    assert(procesos_en_critica == 0);

    /* No quedaron mensajes en los canales (no goroutine leak) */
    assert(len(tareas) == 0);
    assert(len(content_scores) == 0);
    assert(len(collab_scores) == 0);

    /* Los flags de cierre quedaron activos (los canales se cerraron) */
    assert(tareas_cerrado);
    assert(content_scores_cerrado);
    assert(collab_scores_cerrado)
}
