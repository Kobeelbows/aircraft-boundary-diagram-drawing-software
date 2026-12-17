package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"aerobound/internal/aero"
	"aerobound/internal/ui"
)

// NewHandler constructs the HTTP mux serving embedded UI assets and aerospace solver APIs.
func NewHandler(exportDir string) (http.Handler, error) {
	sub, err := fs.Sub(ui.Assets, "assets")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/presets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"presets": aero.BuiltinPresets(),
		})
	})

	mux.HandleFunc("/api/solve", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in aero.DesignInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无效的 JSON 参数: " + err.Error()})
			return
		}
		res := aero.Solve(in)
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/export/csv", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in aero.DesignInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res := aero.Solve(in)
		data := aero.ExportCSV(res)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="constraint_curves.csv"`)
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/export/report", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var in aero.DesignInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res := aero.Solve(in)
		md := aero.ExportMarkdownReport(res)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="sizing_report.md"`)
		_, _ = w.Write([]byte(md))
	})

	mux.HandleFunc("/api/save-file", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Filename string `json:"filename"`
			Content  string `json:"content"`
			IsBase64 bool   `json:"is_base64"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		cleanName := sanitizeFilename(req.Filename)
		if cleanName == "" {
			cleanName = "export.txt"
		}
		if err := os.MkdirAll(exportDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var raw []byte
		if req.IsBase64 {
			decoded, err := base64.StdEncoding.DecodeString(req.Content)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "base64 解码失败: " + err.Error()})
				return
			}
			raw = decoded
		} else {
			raw = []byte(req.Content)
		}
		target := filepath.Join(exportDir, cleanName)
		if err := os.WriteFile(target, raw, 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"path": target,
			"msg":  fmt.Sprintf("已保存至 %s", target),
		})
	})

	return mux, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	replacer := strings.NewReplacer("<", "_", ">", "_", ":", "_", "\"", "_", "/", "_", "\\", "_", "|", "_", "?", "_", "*", "_")
	return replacer.Replace(name)
}
