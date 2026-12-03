package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/NasitSony/clusterview-operator/internal/aggregate"
)

//go:embed static
var staticFS embed.FS

// Server serves the cluster view API. It implements manager.Runnable so the
// controller-runtime manager owns its lifecycle and shutdown.
type Server struct {
	Client client.Client
	Addr   string
}

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/nodes/", s.handleNodePods)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return err
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	srv := &http.Server{Addr: s.Addr, Handler: mux}

	go func() {
		<-ctx.Done()
		sc, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sc)
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var nodes corev1.NodeList
	if err := s.Client.List(ctx, &nodes); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var pods corev1.PodList
	if err := s.Client.List(ctx, &pods); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, aggregate.ClusterState(&nodes, &pods))
}

func (s *Server) handleNodePods(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/nodes/"), "/pods")
	if name == "" {
		http.Error(w, "node name required", http.StatusBadRequest)
		return
	}

	var pods corev1.PodList
	if err := s.Client.List(r.Context(), &pods,
		client.MatchingFields{"spec.nodeName": name}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, toPodDetails(&pods))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type PodDetail struct {
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	Phase        string `json:"phase"`
	RestartCount int32  `json:"restartCount"`
	NodeName     string `json:"nodeName"`
}

func toPodDetails(pods *corev1.PodList) []PodDetail {
	out := make([]PodDetail, 0, len(pods.Items))
	for i := range pods.Items {
		p := &pods.Items[i]
		var restarts int32
		for _, cs := range p.Status.ContainerStatuses {
			restarts += cs.RestartCount
		}
		out = append(out, PodDetail{
			Name:         p.Name,
			Namespace:    p.Namespace,
			Phase:        string(p.Status.Phase),
			RestartCount: restarts,
			NodeName:     p.Spec.NodeName,
		})
	}
	return out
}
