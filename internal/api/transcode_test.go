// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestOnDemandTranscodeAndCache(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	src := t.TempDir()
	input := filepath.Join(src, "legacy.avi")
	ffOut, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=red:s=1280x720:d=1.5", "-c:v", "mpeg4", input).CombinedOutput()
	if err != nil {
		t.Fatalf("generate test avi failed: %v %s", err, ffOut)
	}
	e := newTestServer(t, src)
	e.login(t)
	scanAndWait(t, e)
	b := browseItems(t, e, "source=main")
	if len(b.Items) != 1 {
		t.Fatal("expected avi to be scanned")
	}
	id := b.Items[0].ID

	if r, _ := e.do("POST", "/api/media/"+itoa(id)+"/transcode", map[string]any{"profile": "720p"}); r.StatusCode != 409 {
		t.Fatalf("disabled transcode should return 409, got %d", r.StatusCode)
	}
	cfg := e.srv.Config()
	cfg.Transcode.Enabled = true
	cfg.Transcode.CacheMaxMB = 64
	if err := e.srv.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.do("POST", "/api/media/"+itoa(id)+"/transcode", map[string]any{"profile": "bad"}); r.StatusCode != 400 {
		t.Fatalf("invalid profile should return 400, got %d", r.StatusCode)
	}
	r, out := e.do("POST", "/api/media/"+itoa(id)+"/transcode", map[string]any{"profile": "720p"})
	if r.StatusCode != 202 {
		t.Fatalf("transcode enqueue failed: %d %#v", r.StatusCode, out)
	}
	deadline := time.Now().Add(45 * time.Second)
	var st map[string]any
	for time.Now().Before(deadline) {
		r, st = e.do("GET", "/api/media/"+itoa(id)+"/transcode?profile=720p", nil)
		if r.StatusCode == 200 && st["status"] == "done" {
			break
		}
		if st["status"] == "failed" {
			t.Fatalf("transcode failed: %#v", st)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if st["status"] != "done" {
		t.Fatalf("transcode timed out: %#v", st)
	}
	cacheFile := filepath.Join(e.srv.opts.DataDir, "cache", strconv.FormatInt(id, 10), "720p", "out.mp4")
	req, _ := http.NewRequest("GET", e.base+"/api/media/"+itoa(id)+"/stream?variant=720p", nil)
	req.Header.Set("Range", "bytes=0-1023")
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || len(body) != 1024 || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("transcode stream invalid: status=%d len=%d type=%s", resp.StatusCode, len(body), resp.Header.Get("Content-Type"))
	}
	probe, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name,height", "-of", "json", cacheFile).CombinedOutput()
	if err != nil || !bytes.Contains(probe, []byte(`"codec_name": "h264"`)) || !bytes.Contains(probe, []byte(`"height": 720`)) {
		t.Fatalf("ffprobe unexpected: %s %v", probe, err)
	}

	// Cache LRU: create an old 2 MB entry and lower cache limit to 1 MB. Cleanup
	// must evict at least the old large entry.
	fakeDir := filepath.Join(e.srv.opts.DataDir, "cache", "999999")
	if err := os.MkdirAll(fakeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	fakeFile := filepath.Join(fakeDir, "out.mp4")
	f, err := os.OpenFile(fakeFile, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(2 * 1024 * 1024); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	_ = os.Chtimes(fakeFile, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	cfg.Transcode.CacheMaxMB = 1
	_ = e.srv.SetConfig(cfg)
	e.srv.transcoder.Cleanup()
	if _, err := os.Stat(fakeFile); err == nil {
		t.Fatal("LRU cleanup did not evict old oversized cache entry")
	}
}

func TestRealtimeHLSTranscodeAndSeek(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	src := t.TempDir()
	input := filepath.Join(src, "clip.mkv")
	ffOut, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=1280x720:rate=25:duration=9",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=9",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", input).CombinedOutput()
	if err != nil {
		t.Fatalf("generate test mkv failed: %v %s", err, ffOut)
	}

	e := newTestServer(t, src)
	e.login(t)
	scanAndWait(t, e)
	b := browseItems(t, e, "source=main")
	if len(b.Items) != 1 {
		t.Fatal("expected mkv to be scanned")
	}
	id := b.Items[0].ID

	// Capabilities endpoint should work even when disabled.
	r, caps := e.do("GET", "/api/transcode/capabilities", nil)
	if r.StatusCode != 200 || caps["ffmpeg_found"] != true || caps["ffprobe_found"] != true {
		t.Fatalf("unexpected capabilities: %d %#v", r.StatusCode, caps)
	}

	// Disabled transcode returns 409 on HLS playlist.
	resp, err := e.client.Get(e.base + "/api/media/" + itoa(id) + "/hls/540p/index.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("disabled HLS should return 409, got %d", resp.StatusCode)
	}

	// Enable transcoding with 3s segments so a 9s clip yields 3 segments (0, 1, 2).
	cfg := e.srv.Config()
	cfg.Transcode.Enabled = true
	cfg.Transcode.SegmentSeconds = 3
	if err := e.srv.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}

	resp, err = e.client.Get(e.base + "/api/media/" + itoa(id) + "/hls/540p/index.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	m3u8Bytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	m3u8 := string(m3u8Bytes)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(m3u8Bytes, []byte("#EXT-X-PLAYLIST-TYPE:VOD")) || !bytes.Contains(m3u8Bytes, []byte("seg-00000.ts")) || !bytes.Contains(m3u8Bytes, []byte("seg-00002.ts")) {
		t.Fatalf("unexpected m3u8 (%d): %s", resp.StatusCode, m3u8)
	}

	// Request first segment (seg-00000.ts).
	resp, err = e.client.Get(e.base + "/api/media/" + itoa(id) + "/hls/540p/seg-00000.ts")
	if err != nil {
		t.Fatal(err)
	}
	seg0, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(seg0) < 188 || seg0[0] != 0x47 {
		t.Fatalf("seg-00000.ts invalid: status=%d len=%d first=%x", resp.StatusCode, len(seg0), func() byte {
			if len(seg0) > 0 {
				return seg0[0]
			}
			return 0
		}())
	}

	// Seek directly to final segment (seg-00002.ts).
	resp, err = e.client.Get(e.base + "/api/media/" + itoa(id) + "/hls/540p/seg-00002.ts")
	if err != nil {
		t.Fatal(err)
	}
	seg2, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(seg2) < 188 || seg2[0] != 0x47 {
		t.Fatalf("seg-00002.ts invalid: status=%d len=%d", resp.StatusCode, len(seg2))
	}

	// Explicit session stop should succeed.
	r, _ = e.do("DELETE", "/api/media/"+itoa(id)+"/hls/540p", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("DELETE hls session expected 200, got %d", r.StatusCode)
	}
}
