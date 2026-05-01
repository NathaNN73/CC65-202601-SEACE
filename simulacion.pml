/* ============================================================
   Modelado en Promela - Recomendador hibrido concurrente
   para SEACE (Matcher de Contrataciones del Estado)
   ============================================================
   ALGORITMO SIMULADO: el recomendador hibrido del caso de uso
   (NO la limpieza de datos)
   
   REGLA DE ORO VERIFICADA: exclusion mutua sobre score_final_sum
   mediante assert(procesos_en_critica <= 1)
   ============================================================ */

#define N_CONVOCATORIAS 3
#define CHAN_CAP        3

mtype = { FREE, BUSY };
mtype score_mutex = FREE;

/* Fan-out: el productor envia cada convocatoria a AMBOS canales */
chan ch_content = [CHAN_CAP] of { int };
chan ch_collab  = [CHAN_CAP] of { int };

/* Fan-in: los workers envian sus scores a la Fusion */
chan content_scores = [CHAN_CAP] of { int, int };
chan collab_scores  = [CHAN_CAP] of { int, int };

/* Variables de monitoreo */
int procesadas_content = 0;
int procesadas_collab  = 0;
int fusionadas         = 0;
int score_final_sum    = 0;
int wg_done            = 0;

/* Variable critica para verificar la REGLA DE ORO */
int procesos_en_critica = 0;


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


proctype Producer() {
    int i = 0;
    do
    :: (i < N_CONVOCATORIAS) ->
          ch_content ! i;
          ch_collab  ! i;
          i++
    :: (i >= N_CONVOCATORIAS) -> break
    od
}


proctype ContentWorker() {
    int conv_id;
    int score_c;

    do
    :: procesadas_content < N_CONVOCATORIAS ->
          ch_content ? conv_id;
          if
          :: score_c = 30
          :: score_c = 50
          :: score_c = 70
          fi;
          content_scores ! conv_id, score_c;
          procesadas_content++
    :: procesadas_content >= N_CONVOCATORIAS -> break
    od
}


proctype CollabWorker() {
    int conv_id;
    int score_k;

    do
    :: procesadas_collab < N_CONVOCATORIAS ->
          ch_collab ? conv_id;
          if
          :: score_k = 20
          :: score_k = 40
          :: score_k = 60
          fi;
          collab_scores ! conv_id, score_k;
          procesadas_collab++
    :: procesadas_collab >= N_CONVOCATORIAS -> break
    od
}


proctype Fusion() {
    int id_c, score_c;
    int id_k, score_k;
    int score_fusion;

    do
    :: fusionadas < N_CONVOCATORIAS ->
          content_scores ? id_c, score_c;
          collab_scores  ? id_k, score_k;

          /* sync.WaitGroup.Done() simulado */
          wg_done++;

          /* Fusion ponderada: 60% content + 40% collaborative */
          score_fusion = (score_c * 6 + score_k * 4) / 10;

          /* SECCION CRITICA: protegida por exclusion mutua */
          lock();
          score_final_sum = score_final_sum + score_fusion;
          fusionadas++;
          unlock()
    :: fusionadas >= N_CONVOCATORIAS -> break
    od
}

/* ---------- init: orquestador principal ---------- */
init {
    atomic {
        run Producer();
        run ContentWorker();
        run CollabWorker();
        run Fusion()
    }


    (_nr_pr == 1);

    assert(procesadas_content == N_CONVOCATORIAS);
    assert(procesadas_collab  == N_CONVOCATORIAS);
    assert(fusionadas         == N_CONVOCATORIAS);
    

    assert(score_final_sum    >= 0);
    
  
    assert(score_mutex        == FREE);
    assert(procesos_en_critica == 0)
}