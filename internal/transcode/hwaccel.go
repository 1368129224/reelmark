// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package transcode

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HWMode represents the chosen hardware acceleration pipeline for an FFmpeg run.
type HWMode string

const (
	HWModeNone        HWMode = "none"
	HWModeVAAPIHybrid HWMode = "vaapi_hybrid" // SW decode + VAAPI scale/upload + h264_vaapi
	HWModeVAAPIFull   HWMode = "vaapi_full"   // VAAPI decode + scale_vaapi + h264_vaapi
)

// MediaProbe holds minimal stream metadata required for HLS segmentation and HWAccel selection.
type MediaProbe struct {
	Duration   float64
	Width      int
	Height     int
	VideoCodec string
	PixFmt     string
	HasAudio   bool
}

// FFprobePath derives the ffprobe executable path from a configured ffmpeg path.
func FFprobePath(ffmpegBin string) string {
	ffmpegBin = strings.TrimSpace(ffmpegBin)
	if ffmpegBin == "" || ffmpegBin == "ffmpeg" {
		return "ffprobe"
	}
	dir := filepath.Dir(ffmpegBin)
	base := filepath.Base(ffmpegBin)
	if strings.Contains(strings.ToLower(base), "ffmpeg") {
		replaced := strings.Replace(base, "ffmpeg", "ffprobe", 1)
		if replaced == base {
			replaced = strings.Replace(strings.ToLower(base), "ffmpeg", "ffprobe", 1)
		}
		if dir == "." {
			return replaced
		}
		return filepath.Join(dir, replaced)
	}
	return "ffprobe"
}

// ProbeMedia inspects src with ffprobe to obtain duration, dimensions, codec, and audio presence.
func ProbeMedia(ctx context.Context, ffmpegBin, src string) (MediaProbe, error) {
	probeBin := FFprobePath(ffmpegBin)
	if _, err := exec.LookPath(probeBin); err != nil {
		return MediaProbe{}, fmt.Errorf("找不到 ffprobe：%s", probeBin)
	}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pctx, probeBin, // #nosec G204 -- operator binary, fixed args
		"-v", "error",
		"-show_entries", "format=duration:stream=codec_type,codec_name,width,height,pix_fmt",
		"-of", "json",
		src,
	)
	out, err := cmd.Output()
	if err != nil {
		return MediaProbe{}, fmt.Errorf("ffprobe 探测失败: %w", err)
	}
	var parsed struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			PixFmt    string `json:"pix_fmt"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return MediaProbe{}, fmt.Errorf("解析 ffprobe 输出失败: %w", err)
	}
	var mp MediaProbe
	if d, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); err == nil && d > 0 && !math.IsNaN(d) && !math.IsInf(d, 0) {
		mp.Duration = d
	}
	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			if mp.VideoCodec == "" {
				mp.VideoCodec = strings.ToLower(st.CodecName)
				mp.Width = st.Width
				mp.Height = st.Height
				mp.PixFmt = strings.ToLower(st.PixFmt)
			}
		case "audio":
			mp.HasAudio = true
		}
	}
	return mp, nil
}

type vaapiCacheEntry struct {
	ok        bool
	checkedAt time.Time
}

var (
	vaapiMu    sync.Mutex
	vaapiCache = map[string]vaapiCacheEntry{}
)

// DetectVAAPI checks whether the configured VAAPI render node can encode H.264 with ffmpeg.
// Results are cached briefly to avoid spawning a probe process per request.
func DetectVAAPI(ctx context.Context, ffmpegBin, device string) bool {
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}
	if device == "" {
		device = "/dev/dri/renderD128"
	}
	key := ffmpegBin + "|" + device
	vaapiMu.Lock()
	if ent, ok := vaapiCache[key]; ok && time.Since(ent.checkedAt) < 2*time.Minute {
		vaapiMu.Unlock()
		return ent.ok
	}
	vaapiMu.Unlock()

	ok := probeVAAPIOnce(ctx, ffmpegBin, device)
	vaapiMu.Lock()
	vaapiCache[key] = vaapiCacheEntry{ok: ok, checkedAt: time.Now()}
	vaapiMu.Unlock()
	return ok
}

func probeVAAPIOnce(ctx context.Context, ffmpegBin, device string) bool {
	if _, err := os.Stat(device); err != nil {
		return false
	}
	if _, err := exec.LookPath(ffmpegBin); err != nil {
		return false
	}
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pctx, ffmpegBin, // #nosec G204 -- operator binary, fixed args
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-init_hw_device", "vaapi=va:"+device,
		"-filter_hw_device", "va",
		"-f", "lavfi", "-i", "color=c=black:s=64x64:d=0.1",
		"-vf", "format=nv12,hwupload",
		"-c:v", "h264_vaapi",
		"-frames:v", "1",
		"-f", "null", "-",
	)
	return cmd.Run() == nil
}

// SupportsFullVAAPIDecode reports whether the input stream is likely decodable in hardware
// on common Intel Gen8+ iGPUs (VAAPI iHD/i965) without hitting unsupported profile errors
// or accidentally upscaling videos whose dimensions were not probed.
func SupportsFullVAAPIDecode(p MediaProbe) bool {
	if p.VideoCodec == "" || p.Width <= 0 || p.Height <= 0 {
		return false
	}
	// 10-bit/12-bit 4:2:2 or 4:4:4 often fail direct VAAPI decode -> scale_vaapi nv12 on older Gen9 iGPUs.
	if strings.Contains(p.PixFmt, "422") || strings.Contains(p.PixFmt, "444") || strings.Contains(p.PixFmt, "12") {
		return false
	}
	switch p.VideoCodec {
	case "h264", "hevc", "vp8", "vp9", "mpeg2video", "vc1":
		return true
	default:
		return false
	}
}

// TargetDimensions computes an even-aligned (width, height) capped at maxH without upscaling.
// Returns (0, 0) if source dimensions are unknown.
func TargetDimensions(srcW, srcH, maxH int) (int, int) {
	if srcW <= 0 || srcH <= 0 || maxH <= 0 {
		return 0, 0
	}
	h := srcH
	w := srcW
	if h > maxH {
		w = int(math.Round(float64(srcW) * float64(maxH) / float64(srcH)))
		h = maxH
	}
	// Align to even numbers required by H.264 / NV12 / YUV420P.
	w = (w / 2) * 2
	h = (h / 2) * 2
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

// CandidateHWModes returns the ordered fallback chain of hardware acceleration modes to try.
func CandidateHWModes(ctx context.Context, hwaccel, ffmpegBin, device string, probe MediaProbe) []HWMode {
	mode := strings.ToLower(strings.TrimSpace(hwaccel))
	if mode == "" {
		mode = "auto"
	}
	if mode == "none" {
		return []HWMode{HWModeNone}
	}
	if !DetectVAAPI(ctx, ffmpegBin, device) {
		return []HWMode{HWModeNone}
	}
	if SupportsFullVAAPIDecode(probe) {
		return []HWMode{HWModeVAAPIFull, HWModeVAAPIHybrid, HWModeNone}
	}
	return []HWMode{HWModeVAAPIHybrid, HWModeNone}
}

// BuildVideoArgs returns FFmpeg pre-input and output video arguments for the requested mode and profile.
func BuildVideoArgs(mode HWMode, device string, p Profile, probe MediaProbe) (preInput []string, videoOut []string) {
	if device == "" {
		device = "/dev/dri/renderD128"
	}
	tw, th := TargetDimensions(probe.Width, probe.Height, p.Height)
	qp := p.CRF
	if qp == "" {
		qp = "26"
	}
	switch mode {
	case HWModeVAAPIFull:
		preInput = []string{
			"-hwaccel", "vaapi",
			"-hwaccel_device", device,
			"-hwaccel_output_format", "vaapi",
		}
		vf := "scale_vaapi=format=nv12"
		if tw > 0 && th > 0 {
			vf = fmt.Sprintf("scale_vaapi=w=%d:h=%d:format=nv12", tw, th)
		} else {
			vf = fmt.Sprintf("scale_vaapi=w=-2:h=%d:format=nv12", p.Height)
		}
		videoOut = []string{
			"-vf", vf,
			"-c:v", "h264_vaapi",
			"-qp", qp,
		}
	case HWModeVAAPIHybrid:
		preInput = []string{
			"-vaapi_device", device,
		}
		var vf string
		if tw > 0 && th > 0 {
			vf = fmt.Sprintf("scale=%d:%d,format=nv12,hwupload", tw, th)
		} else {
			vf = fmt.Sprintf("scale=-2:'min(%d\\,ih)':force_original_aspect_ratio=decrease,format=nv12,hwupload", p.Height)
		}
		videoOut = []string{
			"-vf", vf,
			"-c:v", "h264_vaapi",
			"-qp", qp,
		}
	default:
		var vf string
		if tw > 0 && th > 0 {
			vf = fmt.Sprintf("scale=%d:%d", tw, th)
		} else {
			vf = fmt.Sprintf("scale=-2:'min(%d\\,ih)':force_original_aspect_ratio=decrease", p.Height)
		}
		videoOut = []string{
			"-vf", vf,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", qp,
			"-pix_fmt", "yuv420p",
		}
	}
	return preInput, videoOut
}
