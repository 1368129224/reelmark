// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strings"
)

func (s *Server) handleManifest(w http.ResponseWriter, _ *http.Request) {
	base := s.u("")
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "reelmark", "short_name": "reelmark", "description": "视频审片、打分与整理",
		"start_url": base + "/m", "scope": base + "/", "display": "standalone",
		"background_color": "#0f172a", "theme_color": "#2563eb", "lang": "zh-CN",
		"icons": []map[string]any{
			{"src": base + "/icons/192.png", "sizes": "192x192", "type": "image/png"},
			{"src": base + "/icons/512.png", "sizes": "512x512", "type": "image/png"},
			{"src": base + "/icons/maskable-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
		},
	})
}

func (s *Server) handleServiceWorker(w http.ResponseWriter, _ *http.Request) {
	base := s.u("")
	js := fmt.Sprintf(`const CACHE='reelmark-static-v4';
const SHELL=%s;
self.addEventListener('install',e=>{self.skipWaiting();e.waitUntil(caches.open(CACHE).then(c=>c.addAll(SHELL)).catch(()=>{}));});
self.addEventListener('activate',e=>{e.waitUntil(caches.keys().then(ks=>Promise.all(ks.filter(k=>k!==CACHE).map(k=>caches.delete(k)))).then(()=>self.clients.claim()));});
self.addEventListener('fetch',e=>{
 const r=e.request; if(r.method!=='GET'||r.headers.has('range'))return;
 const u=new URL(r.url); if(u.origin!==location.origin)return;
 if(u.pathname.startsWith(%q+'/api/')||r.mode==='navigate'||u.pathname.endsWith('/manifest.webmanifest'))return;
 // Network-first for static assets: offline falls back to cache, online always gets current code.
 if(u.pathname.startsWith(%q+'/static/')){e.respondWith(fetch(r).then(res=>{if(res.ok){const copy=res.clone();caches.open(CACHE).then(cc=>cc.put(r,copy));}return res;}).catch(()=>caches.match(r)));}
});
`, jsArray(base+"/static/app.css", base+"/static/organize.js"), base, base)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(js))
}

func jsArray(items ...string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, s := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%q", s)
	}
	b.WriteByte(']')
	return b.String()
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/icons/")
	size, maskable := 0, strings.HasPrefix(name, "maskable-")
	switch name {
	case "192.png":
		size = 192
	case "512.png", "maskable-512.png":
		size = 512
	case "180.png":
		size = 180
	default:
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, renderIcon(size, maskable)); err != nil {
		http.Error(w, "icon error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(buf.Bytes())
}

func renderIcon(size int, maskable bool) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{37, 99, 235, 255}}, image.Point{}, draw.Src)
	// A clean play triangle inside a soft circle, centred with safe maskable padding.
	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size) * 0.33
	if maskable {
		r = float64(size) * 0.29
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(x, y, color.RGBA{219, 234, 254, 255})
			}
			// triangle: x between cx-0.11r and cx+0.35r, widening symmetrically
			tx, ty := dx/r, dy/r
			if tx >= -0.18 && tx <= 0.28 && ty >= -0.45+tx*1.12 && ty <= 0.45-tx*1.12 {
				img.SetRGBA(x, y, color.RGBA{37, 99, 235, 255})
			}
		}
	}
	return img
}
