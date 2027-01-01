import SwiftUI

struct PlayerScreen: View {
    @ObservedObject var vm: ReelmarkViewModel
    @StateObject private var controller = VideoPlayerController()
    @Environment(\.scenePhase) private var scenePhase

    @State private var currentPage: Int = 0
    @State private var verticalDragOffset: CGFloat = 0
    @State private var activeDragAxis: DragAxis = .none

    // Seeking & gesture feedback states
    @State private var isSliderSeeking: Bool = false
    @State private var sliderFraction: Double = 0
    @State private var dragStartPosSec: Double = 0
    @State private var dragPreviewPosSec: Double? = nil
    @State private var dragDeltaSec: Int = 0
    @State private var quickSeekHint: String? = nil
    @State private var rateBurstStars: Int? = nil

    // Edit meta & safety confirmation sheets
    @State private var editMetaTarget: MediaItem? = nil
    @State private var deleteConfirmTarget: MediaItem? = nil
    @State private var organizeConfirmTarget: MediaItem? = nil
    @State private var hudVisible: Bool = true

    // Transient timer tasks
    @State private var quickSeekTask: Task<Void, Never>? = nil
    @State private var rateBurstTask: Task<Void, Never>? = nil

    private enum DragAxis {
        case none, horizontal, vertical
    }

    private var safeIndex: Int {
        guard !vm.items.isEmpty else { return 0 }
        return min(max(currentPage, 0), vm.items.count - 1)
    }

    private var currentItem: MediaItem? {
        guard !vm.items.isEmpty else { return nil }
        return vm.items[safeIndex]
    }

    var body: some View {
        GeometryReader { geo in
            let height = max(geo.size.height, 1)
            let width = max(geo.size.width, 1)

            ZStack {
                Color.black.ignoresSafeArea()

                if vm.items.isEmpty {
                    Color.black
                        .onAppear { vm.closePlayer() }
                } else {
                    // 3-slot vertical pager: prev / current / next
                    ZStack {
                        if safeIndex > 0 {
                            adjacentPreview(item: vm.items[safeIndex - 1], pageNumber: safeIndex)
                                .frame(width: width, height: height)
                                .offset(y: -height + verticalDragOffset)
                        }

                        currentVideoStage(width: width, height: height)
                            .frame(width: width, height: height)
                            .offset(y: verticalDragOffset)

                        if safeIndex < vm.items.count - 1 {
                            adjacentPreview(item: vm.items[safeIndex + 1], pageNumber: safeIndex + 2)
                                .frame(width: width, height: height)
                                .offset(y: height + verticalDragOffset)
                        }
                    }
                    .frame(width: width, height: height)
                    .clipped()
                    .contentShape(Rectangle())
                    .gesture(
                        DragGesture(minimumDistance: 12, coordinateSpace: .local)
                            .onChanged { value in
                                handleDragChanged(value, width: width, height: height)
                            }
                            .onEnded { value in
                                handleDragEnded(value, height: height)
                            }
                    )
                    .onTapGesture(count: 2) { location in
                        handleDoubleTap(at: location, width: width)
                    }
                    .onTapGesture(count: 1) {
                        controller.togglePlayPause()
                    }

                    // Overlay HUD
                    if let item = currentItem {
                        hudOverlay(item: item)
                    }
                }
            }
        }
        .ignoresSafeArea(.keyboard)
        .statusBarHidden(false)
        .onAppear {
            currentPage = min(max(vm.playerStartIndex, 0), max(vm.items.count - 1, 0))
            controller.playbackSpeed = vm.playbackSpeed
            controller.loopEnabled = vm.loopEnabled
            controller.onReportProgress = { mid, pos, dur, ended, playing in
                vm.reportProgress(mediaId: mid, positionSec: pos, durationSec: dur, ended: ended, playing: playing)
            }
            controller.onReportDuration = { mid, dur, w, h in
                vm.reportDuration(mediaId: mid, durationSec: dur, width: w, height: h)
            }
            loadCurrentPage()
        }
        .onDisappear {
            quickSeekTask?.cancel()
            rateBurstTask?.cancel()
            if let cur = currentItem, vm.streamQuality != "orig" {
                vm.stopHlsSession(mediaId: cur.id, profile: vm.streamQuality)
            }
            controller.cleanup()
        }
        .onChange(of: scenePhase) { phase in
            if phase != .active {
                controller.flushCurrentProgress(ended: false)
                controller.pause()
            }
        }
        .onChange(of: vm.playbackSpeed) { newSpeed in
            controller.playbackSpeed = newSpeed
        }
        .onChange(of: vm.loopEnabled) { newLoop in
            controller.loopEnabled = newLoop
        }
        .onChange(of: vm.streamQuality) { _ in
            loadCurrentPage()
        }
        .onChange(of: vm.items.map(\.id)) { _ in
            if vm.items.isEmpty {
                vm.closePlayer()
                return
            }
            let clamped = min(max(currentPage, 0), vm.items.count - 1)
            currentPage = clamped
            loadCurrentPage()
        }
        .onChange(of: controller.currentPositionSec) { pos in
            if !isSliderSeeking && dragPreviewPosSec == nil && controller.durationSec > 0 {
                sliderFraction = min(max(pos / controller.durationSec, 0), 1)
            }
        }
        .sheet(item: $editMetaTarget) { target in
            EditOrgMetaSheet(item: target) { tag, title in
                vm.updateOrgMeta(item: target, tag: tag, title: title)
                editMetaTarget = nil
            }
        }
    }

    // MARK: - Video Stage & Adjacent Preview

    @ViewBuilder
    private func currentVideoStage(width: CGFloat, height: CGFloat) -> some View {
        ZStack {
            AVPlayerLayerView(player: controller.player)
                .ignoresSafeArea()

            if controller.isBuffering && controller.playbackError == nil {
                ProgressView()
                    .scaleEffect(1.3)
                    .tint(.white)
            }

            if let stars = rateBurstStars {
                VStack(spacing: 6) {
                    HStack(spacing: 3) {
                        ForEach(1 ... 5, id: \.self) { i in
                            Image(systemName: i <= stars ? "star.fill" : "star")
                                .font(.system(size: 26))
                                .foregroundColor(i <= stars ? ReelTheme.star : Color.white.opacity(0.4))
                        }
                    }
                    Text(stars > 0 ? "\(stars)星" : "已清除评分")
                        .font(.headline.bold())
                        .foregroundColor(ReelTheme.star)
                }
                .padding(.horizontal, 22)
                .padding(.vertical, 14)
                .background(Color.black.opacity(0.78))
                .cornerRadius(18)
            } else if let hint = quickSeekHint {
                Text(hint)
                    .font(.headline.bold())
                    .foregroundColor(.white)
                    .padding(.horizontal, 20)
                    .padding(.vertical, 12)
                    .background(Color.black.opacity(0.76))
                    .cornerRadius(16)
            } else if let previewPos = dragPreviewPosSec {
                HStack(spacing: 10) {
                    Image(systemName: dragDeltaSec >= 0 ? "forward.fill" : "backward.fill")
                        .font(.title2)
                        .foregroundColor(ReelTheme.accent)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(dragDeltaSec >= 0 ? "+\(dragDeltaSec)s" : "\(dragDeltaSec)s")
                            .font(.headline.bold())
                            .foregroundColor(.white)
                        Text("\(formatDurationSec(previewPos)) / \(formatDurationSec(controller.durationSec))")
                            .font(.caption)
                            .foregroundColor(.white.opacity(0.8))
                    }
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 12)
                .background(Color.black.opacity(0.78))
                .cornerRadius(16)
            } else if !controller.isPlaying && !controller.isBuffering && controller.playbackError == nil {
                Image(systemName: "play.fill")
                    .font(.system(size: 34))
                    .foregroundColor(.white)
                    .frame(width: 68, height: 68)
                    .background(Color.black.opacity(0.55))
                    .clipShape(Circle())
            }

            if let codecHint = controller.videoCodecHint, controller.playbackError == nil {
                VStack(spacing: 8) {
                    Text(codecHint)
                        .font(.caption.weight(.medium))
                        .foregroundColor(ReelTheme.star)
                        .multilineTextAlignment(.center)
                    if vm.capabilities.transcode && vm.streamQuality == "orig" {
                        Button("转码播放 (720p)") {
                            vm.setStreamQuality("720p")
                        }
                        .font(.caption.weight(.semibold))
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(ReelTheme.accent)
                        .foregroundColor(.white)
                        .clipShape(Capsule())
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(Color.black.opacity(0.75))
                .cornerRadius(12)
                .padding(.horizontal, 32)
            }

            if let errorMsg = controller.playbackError {
                VStack(spacing: 10) {
                    Text(errorMsg)
                        .font(.subheadline)
                        .foregroundColor(ReelTheme.danger)
                        .multilineTextAlignment(.center)
                    HStack(spacing: 16) {
                        Button("重试播放") {
                            controller.retry()
                        }
                        .font(.subheadline.weight(.semibold))
                        .foregroundColor(ReelTheme.accent)
                        if vm.capabilities.transcode && vm.streamQuality == "orig" {
                            Button("转码播放 (720p)") {
                                vm.setStreamQuality("720p")
                            }
                            .font(.subheadline.weight(.semibold))
                            .foregroundColor(ReelTheme.star)
                        }
                    }
                }
                .padding(16)
                .background(ReelTheme.surface.opacity(0.92))
                .cornerRadius(14)
                .padding(.horizontal, 28)
            }
        }
    }

    private func adjacentPreview(item: MediaItem, pageNumber: Int) -> some View {
        ZStack {
            Color.black
            VStack(spacing: 8) {
                Text(item.organizedFileName)
                    .font(.headline)
                    .foregroundColor(.white.opacity(0.85))
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
                Text("\(pageNumber) / \(vm.items.count)")
                    .font(.caption)
                    .foregroundColor(ReelTheme.muted)
            }
            .padding(24)
        }
    }

    // MARK: - HUD Overlay

    private func hudOverlay(item: MediaItem) -> some View {
        ZStack {
            // Top gradient bar
            VStack {
                HStack(alignment: .center, spacing: 8) {
                    Button {
                        controller.flushCurrentProgress(ended: false)
                        vm.closePlayer()
                    } label: {
                        Image(systemName: "chevron.left")
                            .font(.system(size: 19, weight: .semibold))
                            .foregroundColor(.white)
                            .frame(width: 38, height: 38)
                    }

                    VStack(alignment: .leading, spacing: 2) {
                        Text(item.organizedFileName)
                            .font(.subheadline.weight(.semibold))
                            .foregroundColor(.white)
                            .lineLimit(2)
                        HStack(spacing: 8) {
                            Text("\(safeIndex + 1) / \(vm.items.count)")
                                .font(.caption2)
                                .foregroundColor(.white.opacity(0.8))
                            if item.watched {
                                Text("已看")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(ReelTheme.watched)
                            }
                            let res = controller.liveResolution.isEmpty ? item.resolutionText : controller.liveResolution
                            if !res.isEmpty {
                                Text(res)
                                    .font(.caption2)
                                    .foregroundColor(.white.opacity(0.72))
                            }
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)

                    if vm.capabilities.transcode {
                        Menu {
                            Button {
                                vm.setTranscodeEnabled(!vm.transcodeEnabled)
                            } label: {
                                Label(
                                    vm.transcodeEnabled ? "实时转码：已开启" : "实时转码：已关闭",
                                    systemImage: vm.transcodeEnabled ? "bolt.fill" : "bolt.slash"
                                )
                            }

                            Divider()

                            ForEach([("orig", "原画（直连）"), ("1080p", "1080p（实时转码）"), ("720p", "720p（实时转码）"), ("540p", "540p（省流转码）")], id: \.0) { key, label in
                                Button {
                                    vm.setStreamQuality(key)
                                } label: {
                                    if vm.streamQuality == key {
                                        Label(label, systemImage: "checkmark")
                                    } else {
                                        Text(label)
                                    }
                                }
                            }
                        } label: {
                            Text(vm.streamQuality == "orig" ? "原画" : vm.streamQuality)
                                .font(.caption.weight(.semibold))
                                .foregroundColor(vm.transcodeEnabled ? ReelTheme.accent : .white)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 6)
                                .background(Color.white.opacity(0.14))
                                .clipShape(Capsule())
                        }
                    }

                    Button {
                        vm.cyclePlaybackSpeed()
                    } label: {
                        HStack(spacing: 3) {
                            Image(systemName: "gauge.medium")
                                .font(.caption)
                            Text(speedText(vm.playbackSpeed))
                                .font(.caption.weight(.semibold))
                        }
                        .foregroundColor(.white)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 6)
                        .background(Color.white.opacity(0.14))
                        .clipShape(Capsule())
                    }

                    Button {
                        vm.toggleLoop()
                    } label: {
                        Image(systemName: "repeat.1")
                            .font(.system(size: 17, weight: .semibold))
                            .foregroundColor(vm.loopEnabled ? ReelTheme.accent : .white.opacity(0.75))
                            .frame(width: 34, height: 34)
                    }

                    Button {
                        withAnimation(.easeInOut(duration: 0.18)) {
                            hudVisible.toggle()
                        }
                    } label: {
                        Image(systemName: hudVisible ? "eye" : "eye.slash")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundColor(.white.opacity(0.85))
                            .frame(width: 34, height: 34)
                    }
                }
                .padding(.horizontal, 10)
                .padding(.top, 8)
                .padding(.bottom, 16)
                .background(
                    LinearGradient(
                        colors: [Color.black.opacity(0.8), Color.clear],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                    .ignoresSafeArea(edges: .top)
                )

                if let toast = vm.toastMessage {
                    Text(toast)
                        .font(.subheadline.weight(.medium))
                        .foregroundColor(.white)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .background(Color.black.opacity(0.78))
                        .clipShape(Capsule())
                        .padding(.top, 4)
                }

                Spacer()
            }

            // Left & Right side quick actions
            if hudVisible {
                HStack {
                    VStack(spacing: 14) {
                        SideActionButton(
                            systemImage: item.watched ? "checkmark.circle.fill" : "checkmark.circle",
                            label: item.watched ? "已看" : "未看",
                            tint: item.watched ? ReelTheme.watched : .white
                        ) {
                            vm.toggleWatched(item: item)
                        }
                        SideActionButton(
                            systemImage: "pencil",
                            label: "分类",
                            tint: .white
                        ) {
                            editMetaTarget = item
                        }
                    }
                    .padding(.leading, 10)

                    Spacer()

                    VStack(spacing: 14) {
                        SideActionButton(
                            systemImage: "forward.end.fill",
                            label: vm.autoAdvanceOnRate ? "自动切" : "停留",
                            tint: vm.autoAdvanceOnRate ? ReelTheme.star : .white.opacity(0.82)
                        ) {
                            vm.toggleAutoAdvanceOnRate()
                        }
                        if !vm.targets.isEmpty {
                            SideActionButton(
                                systemImage: "folder.badge.gearshape",
                                label: "整理",
                                tint: ReelTheme.accent,
                                enabled: !vm.batchBusy
                            ) {
                                organizeConfirmTarget = item
                            }
                        }
                        SideActionButton(
                            systemImage: "trash.fill",
                            label: "删除",
                            tint: ReelTheme.danger,
                            enabled: vm.deletingMediaId != item.id
                        ) {
                            if vm.capabilities.confirmDelete {
                                deleteConfirmTarget = item
                            } else {
                                controller.stopForDeletion()
                                vm.deleteMedia(item: item)
                            }
                        }
                    }
                    .padding(.trailing, 10)
                }

                // Bottom gradient: Seekbar + 1-5 Star Quick Rating Bar
                VStack {
                Spacer()
                VStack(spacing: 6) {
                    HStack(spacing: 8) {
                        Text(formatDurationSec(isSliderSeeking ? sliderFraction * controller.durationSec : controller.currentPositionSec))
                            .font(.caption2.monospacedDigit())
                            .foregroundColor(.white.opacity(0.85))
                            .frame(minWidth: 40, alignment: .leading)

                        Slider(
                            value: $sliderFraction,
                            in: 0 ... 1,
                            onEditingChanged: { editing in
                                isSliderSeeking = editing
                                controller.setExternalSeeking(editing)
                                if !editing && controller.durationSec > 0 {
                                    controller.seek(to: sliderFraction * controller.durationSec)
                                }
                            }
                        )
                        .tint(ReelTheme.accent)

                        Text(formatDurationSec(controller.durationSec))
                            .font(.caption2.monospacedDigit())
                            .foregroundColor(.white.opacity(0.85))
                            .frame(minWidth: 40, alignment: .trailing)
                    }

                    // 1-5 Star Quick Rating Bar
                    HStack(spacing: 0) {
                        ForEach(1 ... 5, id: \.self) { star in
                            let filled = star <= item.rating
                            Button {
                                handleStarTap(item: item, star: star)
                            } label: {
                                VStack(spacing: 2) {
                                    Image(systemName: filled ? "star.fill" : "star")
                                        .font(.system(size: 28))
                                        .foregroundColor(filled ? ReelTheme.star : .white.opacity(0.75))
                                    Text("\(star)")
                                        .font(.caption2.weight(.semibold))
                                        .foregroundColor(filled ? ReelTheme.star : .white.opacity(0.65))
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 7)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 6)
                    .background(Color.white.opacity(0.12))
                    .cornerRadius(16)

                    Text("上下滑切视频 · 左右滑/双击快进快退 · 点星快速打分")
                        .font(.caption2)
                        .foregroundColor(.white.opacity(0.58))
                }
                .padding(.horizontal, 14)
                .padding(.top, 18)
                .padding(.bottom, 10)
                .background(
                    LinearGradient(
                        colors: [Color.clear, Color.black.opacity(0.88)],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                    .ignoresSafeArea(edges: .bottom)
                )
            }
            }
        }
        .alert("确认彻底删除", isPresented: Binding(
            get: { deleteConfirmTarget != nil },
            set: { if !$0 { deleteConfirmTarget = nil } }
        )) {
            Button("取消", role: .cancel) {
                deleteConfirmTarget = nil
            }
            Button("彻底删除", role: .destructive) {
                if let target = deleteConfirmTarget {
                    deleteConfirmTarget = nil
                    controller.stopForDeletion()
                    vm.deleteMedia(item: target)
                }
            }
        } message: {
            Text("将永久删除源文件「\(deleteConfirmTarget?.name ?? "")」，删除后不可恢复，确定继续吗？")
        }
        .alert("整理当前媒体", isPresented: Binding(
            get: { organizeConfirmTarget != nil },
            set: { if !$0 { organizeConfirmTarget = nil } }
        )) {
            Button("取消", role: .cancel) {
                organizeConfirmTarget = nil
            }
            Button("开始整理") {
                if let target = organizeConfirmTarget {
                    organizeConfirmTarget = nil
                    let chosen = vm.targets.first(where: { $0.id == vm.capabilities.defaultTarget }) ?? vm.targets.first
                    if let tid = chosen?.id {
                        vm.organizeSingleMedia(item: target, targetId: tid)
                    }
                }
            }
        } message: {
            let chosen = vm.targets.first(where: { $0.id == vm.capabilities.defaultTarget }) ?? vm.targets.first
            Text("落盘文件名：\(organizeConfirmTarget?.organizedFileName ?? "")\n目标目录：\(chosen?.name ?? "默认目标")")
        }
    }

    // MARK: - Gestures & Navigation

    private func handleDragChanged(_ value: DragGesture.Value, width: CGFloat, height: CGFloat) {
        let dx = value.translation.width
        let dy = value.translation.height

        if activeDragAxis == .none {
            if abs(dx) > abs(dy) * 1.1 {
                activeDragAxis = .horizontal
                let dur = controller.durationSec
                if dur > 0 {
                    dragStartPosSec = min(max(controller.currentPositionSec, 0), dur)
                    controller.setExternalSeeking(true)
                    dragPreviewPosSec = dragStartPosSec
                    dragDeltaSec = 0
                }
            } else {
                activeDragAxis = .vertical
            }
        }

        switch activeDragAxis {
        case .horizontal:
            let dur = controller.durationSec
            guard dur > 0 else { return }
            let spanSec = min(dur, 120.0)
            let deltaSec = Double(dx / width) * spanSec
            let targetSec = min(max(dragStartPosSec + deltaSec, 0), dur)
            dragPreviewPosSec = targetSec
            dragDeltaSec = Int((targetSec - dragStartPosSec).rounded())
            sliderFraction = min(max(targetSec / dur, 0), 1)

        case .vertical:
            let atTop = safeIndex == 0 && dy > 0
            let atBottom = safeIndex == vm.items.count - 1 && dy < 0
            verticalDragOffset = (atTop || atBottom) ? dy * 0.28 : dy

        case .none:
            break
        }
    }

    private func handleDragEnded(_ value: DragGesture.Value, height: CGFloat) {
        defer { activeDragAxis = .none }

        switch activeDragAxis {
        case .horizontal:
            if let target = dragPreviewPosSec {
                controller.seek(to: target)
            }
            dragPreviewPosSec = nil
            dragDeltaSec = 0
            controller.setExternalSeeking(false)

        case .vertical:
            let dy = value.translation.height
            let predictedDy = value.predictedEndTranslation.height
            let threshold = height * 0.20

            if (dy < -threshold || predictedDy < -height * 0.45) && safeIndex < vm.items.count - 1 {
                animateToPage(safeIndex + 1, height: height, fromOffset: verticalDragOffset)
            } else if (dy > threshold || predictedDy > height * 0.45) && safeIndex > 0 {
                animateToPage(safeIndex - 1, height: height, fromOffset: verticalDragOffset)
            } else {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                    verticalDragOffset = 0
                }
            }

        case .none:
            break
        }
    }

    private func animateToPage(_ targetPage: Int, height: CGFloat, fromOffset: CGFloat = 0) {
        let clamped = min(max(targetPage, 0), max(vm.items.count - 1, 0))
        guard clamped != safeIndex else {
            withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                verticalDragOffset = 0
            }
            return
        }
        let goingNext = clamped > safeIndex
        let slideTarget: CGFloat = goingNext ? -height : height

        withAnimation(.easeOut(duration: 0.18)) {
            verticalDragOffset = slideTarget
        }

        DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) {
            currentPage = clamped
            verticalDragOffset = 0
            loadCurrentPage()
        }
    }

    private func handleDoubleTap(at location: CGPoint, width: CGFloat) {
        guard controller.durationSec > 0 else { return }
        let forward = location.x >= width / 2.0
        controller.seekBy(deltaSec: forward ? 10.0 : -10.0)
        quickSeekTask?.cancel()
        quickSeekHint = forward ? "+10s ⏩" : "⏪ -10s"
        quickSeekTask = Task {
            try? await Task.sleep(nanoseconds: 650_000_000)
            if !Task.isCancelled {
                quickSeekHint = nil
            }
        }
    }

    private func handleStarTap(item: MediaItem, star: Int) {
        let nextStars = item.rating == star ? 0 : star
        rateBurstTask?.cancel()
        rateBurstStars = nextStars
        rateBurstTask = Task {
            try? await Task.sleep(nanoseconds: 650_000_000)
            if !Task.isCancelled {
                rateBurstStars = nil
            }
        }

        let shouldAdvance = vm.autoAdvanceOnRate && item.rating != star && safeIndex < vm.items.count - 1
        let targetNext = safeIndex + 1
        vm.rateMedia(item: item, stars: star) {
            if shouldAdvance {
                Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 260_000_000)
                    let screenH = UIScreen.main.bounds.height
                    animateToPage(targetNext, height: screenH)
                }
            }
        }
    }

    private func loadCurrentPage() {
        guard !vm.items.isEmpty else { return }
        let idx = safeIndex
        let item = vm.items[idx]
        if controller.activeMediaId > 0 && controller.activeQuality != "orig" && (controller.activeMediaId != item.id || controller.activeQuality != vm.streamQuality) {
            vm.stopHlsSession(mediaId: controller.activeMediaId, profile: controller.activeQuality)
        }
        vm.onPlayerPageChanged(idx)
        sliderFraction = 0
        controller.load(
            item: item,
            url: vm.streamUrl(mediaId: item.id, quality: vm.streamQuality),
            headers: vm.streamHeaders(),
            quality: vm.streamQuality
        )
    }

    private func speedText(_ speed: Float) -> String {
        speed.truncatingRemainder(dividingBy: 1) == 0
            ? String(format: "%.1fx", speed)
            : String(format: "%gx", speed)
    }
}

// MARK: - Side Action Button

private struct SideActionButton: View {
    let systemImage: String
    let label: String
    var tint: Color = .white
    var enabled: Bool = true
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(spacing: 3) {
                Image(systemName: systemImage)
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundColor(enabled ? tint : .white.opacity(0.3))
                    .frame(width: 44, height: 44)
                    .background(Color.black.opacity(enabled ? 0.52 : 0.25))
                    .clipShape(Circle())

                Text(label)
                    .font(.caption2)
                    .foregroundColor(enabled ? .white.opacity(0.92) : .white.opacity(0.35))
            }
        }
        .disabled(!enabled)
        .buttonStyle(.plain)
    }
}

// MARK: - Edit Org Meta Sheet

private struct EditOrgMetaSheet: View {
    let item: MediaItem
    let onConfirm: (String, String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var tag: String
    @State private var title: String

    init(item: MediaItem, onConfirm: @escaping (String, String) -> Void) {
        self.item = item
        self.onConfirm = onConfirm
        _tag = State(initialValue: item.effectiveTag)
        _title = State(initialValue: item.displayTitle)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("分类 (Tag)") {
                    TextField("分类", text: $tag)
                        .textInputAutocapitalization(.never)
                }
                Section("名称") {
                    TextField("名称", text: $title)
                        .textInputAutocapitalization(.never)
                }
            }
            .scrollContentBackground(.hidden)
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle("编辑分类与名称")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("保存") {
                        onConfirm(tag, title)
                    }
                }
            }
        }
        .presentationDetents([.medium])
        .preferredColorScheme(.dark)
    }
}
