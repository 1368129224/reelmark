import AVFoundation
import Combine
import SwiftUI
import UIKit

@MainActor
final class VideoPlayerController: ObservableObject {
    let player: AVPlayer = AVPlayer()

    @Published var isPlaying: Bool = false
    @Published var isBuffering: Bool = true
    @Published var playbackError: String? = nil
    @Published var videoCodecHint: String? = nil
    @Published var currentPositionSec: Double = 0.0
    @Published var durationSec: Double = 0.0
    @Published var liveResolution: String = ""

    var activeMediaId: Int64 = -1
    private var activeMediaKind: String = "video"
    var loopEnabled: Bool = false
    var playbackSpeed: Float = 1.0 {
        didSet {
            if #available(iOS 16.0, *) {
                player.defaultRate = playbackSpeed
            }
            if isPlaying {
                player.rate = playbackSpeed
            }
        }
    }

    var onReportProgress: ((Int64, Double, Double, Bool, Bool) -> Void)?
    var onReportDuration: ((Int64, Double, Int, Int) -> Void)?

    private var timeObserver: Any?
    private var statusObservation: NSKeyValueObservation?
    private var timeControlObservation: NSKeyValueObservation?
    private var endObserver: NSObjectProtocol?
    private var failedObserver: NSObjectProtocol?
    private var tickCount: Int = 0
    private var isSeekingExternally: Bool = false
    private var hasReportedDurationForCurrent: Bool = false
    private var pendingResumePosition: Double = 0.0
    private var lastLoadedURL: URL?
    private var lastHeaders: [String: String] = [:]

    init() {
        configureAudioSession()
        attachPlayerObservers()
    }

    private func configureAudioSession() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .moviePlayback, options: [])
        try? session.setActive(true)
    }

    private func attachPlayerObservers() {
        timeControlObservation = player.observe(\.timeControlStatus, options: [.new]) { [weak self] player, _ in
            Task { @MainActor [weak self] in
                guard let self else { return }
                switch player.timeControlStatus {
                case .playing:
                    self.isPlaying = true
                    self.isBuffering = false
                case .waitingToPlayAtSpecifiedRate:
                    self.isPlaying = false
                    self.isBuffering = true
                case .paused:
                    self.isPlaying = false
                    if self.playbackError != nil {
                        self.isBuffering = false
                    }
                @unknown default:
                    break
                }
            }
        }

        let interval = CMTime(seconds: 0.3, preferredTimescale: 600)
        timeObserver = player.addPeriodicTimeObserver(forInterval: interval, queue: .main) { [weak self] time in
            Task { @MainActor [weak self] in
                guard let self else { return }
                let pos = time.seconds
                if pos.isFinite && pos >= 0 && !self.isSeekingExternally {
                    self.currentPositionSec = pos
                }
                if let dur = self.player.currentItem?.duration.seconds, dur.isFinite && dur > 0 {
                    self.durationSec = dur
                }
                self.tickCount += 1
                if self.isPlaying && self.tickCount % 10 == 0 {
                    self.flushCurrentProgress(ended: false)
                }
            }
        }
    }

    func setExternalSeeking(_ seeking: Bool) {
        isSeekingExternally = seeking
    }

    var activeQuality: String = "orig"

    func load(item: MediaItem, url: URL?, headers: [String: String], quality: String = "orig") {
        guard activeMediaId != item.id || activeQuality != quality else { return }
        let sameMedia = activeMediaId == item.id
        let resumeSec = sameMedia ? max(0.0, currentPositionSec) : 0.0
        flushCurrentProgress(ended: false)
        stopAndDetachItem()

        activeMediaId = item.id
        activeQuality = quality
        activeMediaKind = item.kind
        playbackError = nil
        videoCodecHint = nil
        isBuffering = true
        if !sameMedia {
            currentPositionSec = 0.0
            durationSec = max(0.0, item.duration)
            liveResolution = item.resolutionText
        }
        hasReportedDurationForCurrent = false
        lastLoadedURL = url
        lastHeaders = headers

        if sameMedia && resumeSec > 1.0 {
            pendingResumePosition = resumeSec
        } else if !sameMedia && item.position > 2.0 && (item.duration <= 0.0 || item.position < item.duration * 0.95) {
            pendingResumePosition = item.position
        } else {
            pendingResumePosition = 0.0
        }

        guard let url = url else {
            isBuffering = false
            playbackError = "无效的流媒体地址"
            return
        }

        prepareAsset(url: url, headers: headers)
    }

    func retry() {
        guard let url = lastLoadedURL else { return }
        playbackError = nil
        isBuffering = true
        hasReportedDurationForCurrent = false
        stopAndDetachItem()
        prepareAsset(url: url, headers: lastHeaders)
    }

    private func prepareAsset(url: URL, headers: [String: String]) {
        let options: [String: Any] = headers.isEmpty ? [:] : ["AVURLAssetHTTPHeaderFieldsKey": headers]
        let asset = AVURLAsset(url: url, options: options)
        let playerItem = AVPlayerItem(asset: asset)

        statusObservation = playerItem.observe(\.status, options: [.new]) { [weak self] pItem, _ in
            Task { @MainActor [weak self] in
                guard let self else { return }
                switch pItem.status {
                case .readyToPlay:
                    self.playbackError = nil
                    self.isBuffering = false
                    let dur = pItem.duration.seconds
                    if dur.isFinite && dur > 0 {
                        self.durationSec = dur
                    }
                    self.extractVideoSizeAndReport(item: pItem, durationSec: self.durationSec)
                    if self.pendingResumePosition > 0 {
                        let target = self.pendingResumePosition
                        self.pendingResumePosition = 0
                        self.seek(to: target)
                    }
                    self.play()
                case .failed:
                    self.isBuffering = false
                    let desc = pItem.error?.localizedDescription ?? "未知解码错误"
                    self.playbackError = "播放失败：\(desc)"
                case .unknown:
                    break
                @unknown default:
                    break
                }
            }
        }

        endObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemDidPlayToEndTime,
            object: playerItem,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.flushCurrentProgress(ended: true)
                if self.loopEnabled {
                    self.seek(to: 0)
                    self.play()
                } else {
                    self.isPlaying = false
                }
            }
        }

        failedObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemFailedToPlayToEndTime,
            object: playerItem,
            queue: .main
        ) { [weak self] note in
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.isBuffering = false
                let err = note.userInfo?[AVPlayerItemFailedToPlayToEndTimeErrorKey] as? Error
                self.playbackError = "播放中断：\(err?.localizedDescription ?? "网络错误")"
            }
        }

        player.replaceCurrentItem(with: playerItem)
        if #available(iOS 16.0, *) {
            player.defaultRate = playbackSpeed
        }
        player.play()
    }

    private func extractVideoSizeAndReport(item: AVPlayerItem, durationSec: Double) {
        let mid = activeMediaId
        let kind = activeMediaKind
        guard mid > 0, !hasReportedDurationForCurrent else { return }
        hasReportedDurationForCurrent = true

        Task {
            var width = 0
            var height = 0
            var hasPlayableVideo = false
            if let tracks = try? await item.asset.loadTracks(withMediaType: .video) {
                for track in tracks {
                    if let playable = try? await track.load(.isPlayable), playable {
                        hasPlayableVideo = true
                        if width == 0,
                           let size = try? await track.load(.naturalSize),
                           let transform = try? await track.load(.preferredTransform)
                        {
                            let rect = CGRect(origin: .zero, size: size).applying(transform)
                            width = Int(abs(rect.width).rounded())
                            height = Int(abs(rect.height).rounded())
                        }
                    }
                }
            }
            guard self.activeMediaId == mid else { return }
            if kind == "video" && !hasPlayableVideo {
                self.videoCodecHint = "该视频编码不受 iOS 原生硬解支持（仅音频可播）"
            } else {
                self.videoCodecHint = nil
            }
            if width > 0 && height > 0 {
                self.liveResolution = "\(width)×\(height)"
            }
            if durationSec > 0 || width > 0 {
                self.onReportDuration?(mid, durationSec, width, height)
            }
        }
    }

    func togglePlayPause() {
        if isPlaying {
            pause()
        } else {
            if durationSec > 0 && currentPositionSec >= durationSec - 0.3 {
                seek(to: 0)
            }
            play()
        }
    }

    func play() {
        if #available(iOS 16.0, *) {
            player.defaultRate = playbackSpeed
        }
        player.playImmediately(atRate: playbackSpeed)
        isPlaying = true
    }

    func pause() {
        player.pause()
        isPlaying = false
    }

    func seek(to seconds: Double) {
        let clamped = durationSec > 0 ? min(max(seconds, 0), durationSec) : max(seconds, 0)
        currentPositionSec = clamped
        let target = CMTime(seconds: clamped, preferredTimescale: 600)
        player.seek(to: target, toleranceBefore: .zero, toleranceAfter: .zero)
    }

    func seekBy(deltaSec: Double) {
        let base = currentPositionSec
        let next = base + deltaSec
        seek(to: next)
    }

    func flushCurrentProgress(ended: Bool) {
        let mid = activeMediaId
        guard mid > 0 else { return }
        let posSec = max(0.0, currentPositionSec)
        let durSec = max(0.0, durationSec)
        if posSec > 0.2 || ended {
            onReportProgress?(mid, posSec, durSec, ended, isPlaying)
        }
    }

    func stopForDeletion() {
        activeMediaId = -1
        stopAndDetachItem()
    }

    private func stopAndDetachItem() {
        player.pause()
        statusObservation?.invalidate()
        statusObservation = nil
        if let endObserver {
            NotificationCenter.default.removeObserver(endObserver)
            self.endObserver = nil
        }
        if let failedObserver {
            NotificationCenter.default.removeObserver(failedObserver)
            self.failedObserver = nil
        }
        player.replaceCurrentItem(with: nil)
    }

    func cleanup() {
        flushCurrentProgress(ended: false)
        stopAndDetachItem()
        timeControlObservation?.invalidate()
        timeControlObservation = nil
        if let timeObserver {
            player.removeTimeObserver(timeObserver)
            self.timeObserver = nil
        }
    }
}

struct AVPlayerLayerView: UIViewRepresentable {
    let player: AVPlayer

    func makeUIView(context: Context) -> PlayerContainerView {
        let view = PlayerContainerView()
        view.backgroundColor = .black
        view.playerLayer.videoGravity = .resizeAspect
        view.playerLayer.player = player
        return view
    }

    func updateUIView(_ uiView: PlayerContainerView, context: Context) {
        if uiView.playerLayer.player !== player {
            uiView.playerLayer.player = player
        }
    }

    final class PlayerContainerView: UIView {
        override class var layerClass: AnyClass { AVPlayerLayer.self }
        var playerLayer: AVPlayerLayer { layer as! AVPlayerLayer }
    }
}
