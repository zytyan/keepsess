package web

import (
	"net/http"

	"github.com/zytyan/keepsess/internal/settings"
)

func (s *Server) appearance(w http.ResponseWriter, r *http.Request) {
	a := settings.DefaultAppearance()
	if s.settingsHome != "" {
		cfg, err := settings.LoadHome(s.settingsHome)
		if err != nil {
			http.Error(w, "无法读取显示配置，请检查 ~/.keepsess.toml", 500)
			return
		}
		a = cfg.Web.Appearance
	}
	respond(w, map[string]any{"appearance": a, "defaults": settings.DefaultAppearance()})
}
