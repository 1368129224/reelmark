import SwiftUI

struct SettingsScreen: View {
    @ObservedObject var vm: ReelmarkViewModel

    // Server settings form state
    @State private var defaultTarget: String = ""
    @State private var requireWatched: Bool = true
    @State private var keepInList: Bool = true
    @State private var confirmOrganize: Bool = true
    @State private var saveProgress: Bool = true
    @State private var resetOnUnwatch: Bool = true
    @State private var watchedThreshold: Double = 0.9

    // Dialog / sheet states
    @State private var addingSource: Bool = false
    @State private var editingSource: SourceConfigDto? = nil
    @State private var pickingDirForSource: SourceConfigDto? = nil
    @State private var deletingSource: SourceConfigDto? = nil

    @State private var addingTarget: Bool = false
    @State private var editingTarget: TargetConfigDto? = nil
    @State private var pickingDirForTarget: TargetConfigDto? = nil
    @State private var deletingTarget: TargetConfigDto? = nil

    private var bundle: ServerConfigBundle? {
        vm.serverSettings?.config
    }

    private var hostPaths: [String: HostPathInfo] {
        vm.serverSettings?.hostPaths ?? [:]
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            ReelTheme.background
                .ignoresSafeArea()

            VStack(spacing: 0) {
                topBar

                ScrollView {
                    VStack(spacing: 14) {
                        sourcesSection
                        targetsSection
                        clientSection
                        serverSection
                        Spacer(minLength: 24)
                    }
                    .padding(14)
                }
            }

            if let toast = vm.toastMessage {
                Text(toast)
                    .font(.subheadline)
                    .foregroundColor(.white)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 9)
                    .background(Color.black.opacity(0.86))
                    .clipShape(Capsule())
                    .padding(.bottom, 20)
            }
        }
        .onAppear {
            syncServerForm()
        }
        .onChange(of: vm.serverSettings) { _ in
            syncServerForm()
        }
        .sheet(isPresented: $addingSource) {
            EditSourceSheet(
                initial: nil,
                existingIds: Set(bundle?.sources.map(\.id) ?? []),
                onBrowseDirs: vm.browseContainerDirs,
                onMkdirDir: vm.mkdirContainerDir
            ) { origId, updated in
                vm.saveSource(originalId: origId, updated: updated)
            }
        }
        .sheet(item: $editingSource) { src in
            EditSourceSheet(
                initial: src,
                existingIds: Set(bundle?.sources.map(\.id) ?? []),
                onBrowseDirs: vm.browseContainerDirs,
                onMkdirDir: vm.mkdirContainerDir
            ) { origId, updated in
                vm.saveSource(originalId: origId, updated: updated)
            }
        }
        .sheet(item: $pickingDirForSource) { src in
            DirectoryPickerSheet(
                title: "选择「\(src.name)」目录",
                initialPath: src.path,
                onBrowse: vm.browseContainerDirs,
                onMkdir: vm.mkdirContainerDir
            ) { newPath in
                var updated = src
                updated.path = newPath
                vm.saveSource(originalId: src.id, updated: updated)
            }
        }
        .alert("移除源路径？", isPresented: Binding(
            get: { deletingSource != nil },
            set: { if !$0 { deletingSource = nil } }
        )) {
            Button("取消", role: .cancel) { deletingSource = nil }
            Button("移除", role: .destructive) {
                if let src = deletingSource {
                    vm.deleteSource(sourceId: src.id)
                }
                deletingSource = nil
            }
        } message: {
            if let src = deletingSource {
                Text("确定要从配置中移除「\(src.name)」（\(src.path)）吗？不会删除磁盘上的视频文件。")
            }
        }
        .sheet(isPresented: $addingTarget) {
            EditTargetSheet(
                initial: nil,
                existingIds: Set(bundle?.targets.map(\.id) ?? []),
                onBrowseDirs: vm.browseContainerDirs,
                onMkdirDir: vm.mkdirContainerDir
            ) { origId, updated in
                vm.saveTarget(originalId: origId, updated: updated)
            }
        }
        .sheet(item: $editingTarget) { tgt in
            EditTargetSheet(
                initial: tgt,
                existingIds: Set(bundle?.targets.map(\.id) ?? []),
                onBrowseDirs: vm.browseContainerDirs,
                onMkdirDir: vm.mkdirContainerDir
            ) { origId, updated in
                vm.saveTarget(originalId: origId, updated: updated)
            }
        }
        .sheet(item: $pickingDirForTarget) { tgt in
            DirectoryPickerSheet(
                title: "选择「\(tgt.name)」目标目录",
                initialPath: tgt.path,
                onBrowse: vm.browseContainerDirs,
                onMkdir: vm.mkdirContainerDir
            ) { newPath in
                var updated = tgt
                updated.path = newPath
                vm.saveTarget(originalId: tgt.id, updated: updated)
            }
        }
        .alert("移除整理目标？", isPresented: Binding(
            get: { deletingTarget != nil },
            set: { if !$0 { deletingTarget = nil } }
        )) {
            Button("取消", role: .cancel) { deletingTarget = nil }
            Button("移除", role: .destructive) {
                if let tgt = deletingTarget {
                    vm.deleteTarget(targetId: tgt.id)
                }
                deletingTarget = nil
            }
        } message: {
            if let tgt = deletingTarget {
                Text("确定要从配置中移除整理目标「\(tgt.name)」（\(tgt.path)）吗？不会删除磁盘文件。")
            }
        }
    }

    // MARK: - Top Bar

    private var topBar: some View {
        HStack {
            Button {
                vm.closeSettings()
            } label: {
                Image(systemName: "chevron.left")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 36, height: 36)
            }

            Text("设置")
                .font(.headline)
                .foregroundColor(ReelTheme.textPrimary)

            Spacer()

            Button {
                vm.loadSettings()
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 17))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 36, height: 36)
            }
            .disabled(vm.settingsLoading)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(ReelTheme.surface)
    }

    // MARK: - Section 1: Sources

    private var sourcesSection: some View {
        SettingsSectionCard(title: "源路径 (\(bundle?.sources.count ?? 0))") {
            Button {
                addingSource = true
            } label: {
                Label("添加源", systemImage: "plus")
                    .font(.caption.weight(.semibold))
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(ReelTheme.accent)
                    .foregroundColor(.white)
                    .clipShape(Capsule())
            }
            .disabled(bundle == nil || vm.settingsSaving)
        } content: {
            if vm.settingsLoading && bundle == nil {
                HStack {
                    Spacer()
                    ProgressView().tint(ReelTheme.accent)
                    Spacer()
                }
                .padding(.vertical, 12)
            } else if let bundle {
                if bundle.sources.isEmpty {
                    Text("还没有源路径，点击右上角「+ 添加源」选择视频文件夹。")
                        .font(.caption)
                        .foregroundColor(ReelTheme.muted)
                }

                ForEach(bundle.sources) { src in
                    sourceCard(
                        source: src,
                        hostPath: hostPaths["source:\(src.id)"]?.host ?? "",
                        check: vm.pathChecks["source:\(src.id)"]
                    )
                }

                HStack(spacing: 8) {
                    Button {
                        vm.testAllPaths()
                    } label: {
                        Text("检测路径")
                            .font(.subheadline.weight(.medium))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .foregroundColor(ReelTheme.textPrimary)
                            .overlay(
                                RoundedRectangle(cornerRadius: 10)
                                    .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                            )
                    }

                    Button {
                        vm.triggerScanAll()
                    } label: {
                        Text("扫描全部源")
                            .font(.subheadline.weight(.semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(ReelTheme.accent)
                            .foregroundColor(.white)
                            .cornerRadius(10)
                    }
                }
            }
        }
    }

    private func sourceCard(source: SourceConfigDto, hostPath: String, check: PathTestResult?) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(source.name.isEmpty ? source.id : source.name)
                    .font(.subheadline.weight(.semibold))
                    .foregroundColor(ReelTheme.textPrimary)
                    .lineLimit(1)

                pathStatusPill(check: check, okLabel: "✓ 可读")

                Spacer()

                Toggle("", isOn: Binding(
                    get: { source.enabled },
                    set: { vm.toggleSourceEnabled(sourceId: source.id, enabled: $0) }
                ))
                .labelsHidden()
                .tint(ReelTheme.accent)
                .disabled(vm.settingsSaving)
            }

            Text(source.path)
                .font(.caption)
                .foregroundColor(ReelTheme.textPrimary)

            if !hostPath.isEmpty {
                Text("宿主机：\(hostPath)")
                    .font(.caption2)
                    .foregroundColor(ReelTheme.muted)
            }

            if let check, !check.ok, !check.message.isEmpty {
                Text("⚠ \(check.message)")
                    .font(.caption2)
                    .foregroundColor(ReelTheme.danger)
            }

            HStack(spacing: 8) {
                cardOutlineButton("选目录", icon: "folder") {
                    pickingDirForSource = source
                }
                cardOutlineButton("编辑", icon: "pencil") {
                    editingSource = source
                }
                Button {
                    deletingSource = source
                } label: {
                    Image(systemName: "trash")
                        .foregroundColor(ReelTheme.danger)
                        .frame(width: 36, height: 34)
                }
                .disabled(vm.settingsSaving)
            }
        }
        .padding(12)
        .background(ReelTheme.surfaceVariant)
        .cornerRadius(12)
    }

    // MARK: - Section 2: Targets

    private var targetsSection: some View {
        SettingsSectionCard(title: "整理目标路径 (\(bundle?.targets.count ?? 0))") {
            Button {
                addingTarget = true
            } label: {
                Label("添加目标", systemImage: "plus")
                    .font(.caption.weight(.semibold))
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(ReelTheme.accent)
                    .foregroundColor(.white)
                    .clipShape(Capsule())
            }
            .disabled(bundle == nil || vm.settingsSaving)
        } content: {
            if let bundle {
                if bundle.targets.isEmpty {
                    Text("还没有整理目标，点击右上角「+ 添加目标」配置归档目录。")
                        .font(.caption)
                        .foregroundColor(ReelTheme.muted)
                }

                ForEach(bundle.targets) { tgt in
                    targetCard(
                        target: tgt,
                        hostPath: hostPaths["target:\(tgt.id)"]?.host ?? "",
                        check: vm.pathChecks["target:\(tgt.id)"]
                    )
                }
            }
        }
    }

    private func targetCard(target: TargetConfigDto, hostPath: String, check: PathTestResult?) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Text(target.name.isEmpty ? target.id : target.name)
                    .font(.subheadline.weight(.semibold))
                    .foregroundColor(ReelTheme.textPrimary)
                    .lineLimit(1)

                Spacer()

                Text(target.mode == "copy" ? "复制" : "移动")
                    .font(.caption2.weight(.medium))
                    .foregroundColor(ReelTheme.accent)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(ReelTheme.accent.opacity(0.18))
                    .clipShape(Capsule())

                pathStatusPill(check: check, okLabel: "✓ 可写")
            }

            Text(target.path)
                .font(.caption)
                .foregroundColor(ReelTheme.textPrimary)

            if !hostPath.isEmpty {
                Text("宿主机：\(hostPath)")
                    .font(.caption2)
                    .foregroundColor(ReelTheme.muted)
            }

            let subLabel = target.subdirTemplate.isEmpty ? "平铺根目录" : target.subdirTemplate
            Text("子目录：\(subLabel) · 模板：\(target.template)")
                .font(.caption2)
                .foregroundColor(ReelTheme.muted)
                .lineLimit(1)

            if let check, !check.ok, !check.message.isEmpty {
                Text("⚠ \(check.message)")
                    .font(.caption2)
                    .foregroundColor(ReelTheme.danger)
            }

            HStack(spacing: 8) {
                cardOutlineButton("选目录", icon: "folder") {
                    pickingDirForTarget = target
                }
                cardOutlineButton("编辑", icon: "pencil") {
                    editingTarget = target
                }
                Button {
                    deletingTarget = target
                } label: {
                    Image(systemName: "trash")
                        .foregroundColor(ReelTheme.danger)
                        .frame(width: 36, height: 34)
                }
                .disabled(vm.settingsSaving)
            }
        }
        .padding(12)
        .background(ReelTheme.surfaceVariant)
        .cornerRadius(12)
    }

    // MARK: - Section 3: Connection & Client

    private var clientSection: some View {
        SettingsSectionCard(title: "连接与客户端") {
            EmptyView()
        } content: {
            infoLine(label: "服务器", value: vm.serverUrl)
            infoLine(label: "当前账号", value: vm.username)
            infoLine(label: "客户端版本", value: "v\(vm.appVersion)")

            Divider().background(ReelTheme.surfaceVariant)

            switchRow(
                title: "打分后自动切下一条",
                subtitle: "播放界面评 1~5 星后自动上滑到下一个视频",
                isOn: Binding(
                    get: { vm.autoAdvanceOnRate },
                    set: { _ in vm.toggleAutoAdvanceOnRate() }
                )
            )

            switchRow(
                title: "单视频循环播放",
                subtitle: "播完当前视频后自动从头重播",
                isOn: Binding(
                    get: { vm.loopEnabled },
                    set: { _ in vm.toggleLoop() }
                )
            )

            Divider().background(ReelTheme.surfaceVariant)

            switchRow(
                title: "实时转码（HLS）",
                subtitle: "开启后走服务端核显实时转码，关闭则原画直连",
                isOn: Binding(
                    get: { vm.transcodeEnabled },
                    set: { vm.setTranscodeEnabled($0) }
                )
            )

            VStack(alignment: .leading, spacing: 8) {
                Text("默认播放清晰度")
                    .font(.subheadline.weight(.medium))
                    .foregroundColor(ReelTheme.textPrimary)

                HStack(spacing: 8) {
                    ForEach([("orig", "原画"), ("1080p", "1080p"), ("720p", "720p")], id: \.0) { key, label in
                        let selected = vm.streamQuality == key
                        Button {
                            vm.setStreamQuality(key)
                        } label: {
                            Text(label)
                                .font(.subheadline.weight(selected ? .semibold : .medium))
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 8)
                                .foregroundColor(selected ? .white : ReelTheme.textPrimary)
                                .background(selected ? ReelTheme.accent : Color.clear)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 10)
                                        .stroke(selected ? ReelTheme.accent : ReelTheme.muted.opacity(0.45), lineWidth: 1)
                                )
                                .cornerRadius(10)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            HStack(spacing: 10) {
                Button {
                    vm.refreshToken()
                } label: {
                    Text("续期登录")
                        .font(.subheadline.weight(.medium))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .foregroundColor(ReelTheme.textPrimary)
                        .overlay(
                            RoundedRectangle(cornerRadius: 10)
                                .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                        )
                }

                Button {
                    vm.logout()
                } label: {
                    Text("退出登录")
                        .font(.subheadline.weight(.medium))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .foregroundColor(ReelTheme.danger)
                        .overlay(
                            RoundedRectangle(cornerRadius: 10)
                                .stroke(ReelTheme.danger.opacity(0.55), lineWidth: 1)
                        )
                }
            }
        }
    }

    // MARK: - Section 4: Server Settings

    private var serverSection: some View {
        SettingsSectionCard(title: "服务端播放与整理设置") {
            EmptyView()
        } content: {
            if !vm.settingsError.isEmpty {
                Text(vm.settingsError)
                    .font(.caption)
                    .foregroundColor(ReelTheme.danger)
            } else if let bundle {
                if !bundle.targets.isEmpty {
                    Text("默认整理目标")
                        .font(.caption)
                        .foregroundColor(ReelTheme.muted)
                    ForEach(bundle.targets) { tgt in
                        let selected = defaultTarget == tgt.id
                        Button {
                            defaultTarget = tgt.id
                        } label: {
                            HStack(spacing: 10) {
                                Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                                    .foregroundColor(selected ? ReelTheme.accent : ReelTheme.muted)
                                Text("\(tgt.name) (\(tgt.id))")
                                    .font(.subheadline)
                                    .foregroundColor(ReelTheme.textPrimary)
                                Spacer()
                            }
                            .padding(.vertical, 4)
                        }
                        .buttonStyle(.plain)
                    }
                    Divider().background(ReelTheme.surfaceVariant)
                }

                switchRow(
                    title: "整理前要求已观看",
                    subtitle: "整理中心默认只筛选已看视频",
                    isOn: $requireWatched
                )
                switchRow(
                    title: "复制整理后保留在列表",
                    subtitle: "copy 模式整理后仍在列表中显示并打标签",
                    isOn: $keepInList
                )
                switchRow(
                    title: "整理中心执行前确认",
                    subtitle: "整理中心点击整理时弹出确认提示",
                    isOn: $confirmOrganize
                )

                Divider().background(ReelTheme.surfaceVariant)

                switchRow(
                    title: "保存播放续播进度",
                    subtitle: "切走视频时记录当前播放秒数",
                    isOn: $saveProgress
                )
                switchRow(
                    title: "标为未看时重置进度",
                    subtitle: "手动取消已看后从头播放",
                    isOn: $resetOnUnwatch
                )

                VStack(alignment: .leading, spacing: 4) {
                    Text("自动标记已看阈值：\(Int((watchedThreshold * 100.0).rounded()))%")
                        .font(.subheadline)
                        .foregroundColor(ReelTheme.textPrimary)
                    Slider(value: $watchedThreshold, in: 0 ... 1, step: 0.05)
                        .tint(ReelTheme.accent)
                }

                Button {
                    var nextOrg = bundle.organize
                    nextOrg.defaultTarget = defaultTarget
                    nextOrg.requireWatched = requireWatched
                    nextOrg.keepOrganizedInList = keepInList
                    nextOrg.confirmOrganize = confirmOrganize

                    var nextPlay = bundle.playback
                    nextPlay.watchedThreshold = watchedThreshold
                    nextPlay.saveProgress = saveProgress
                    nextPlay.resetProgressOnUnwatch = resetOnUnwatch

                    vm.saveServerSettings(organize: nextOrg, playback: nextPlay)
                } label: {
                    Group {
                        if vm.settingsSaving {
                            ProgressView().tint(.white)
                        } else {
                            Text("保存服务端设置")
                                .font(.subheadline.weight(.semibold))
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
                    .background(ReelTheme.accent)
                    .foregroundColor(.white)
                    .cornerRadius(12)
                }
                .disabled(vm.settingsSaving)
            }
        }
    }

    // MARK: - Helpers

    private func syncServerForm() {
        guard let bundle = vm.serverSettings?.config else { return }
        defaultTarget = bundle.organize.defaultTarget
        requireWatched = bundle.organize.requireWatched
        keepInList = bundle.organize.keepOrganizedInList
        confirmOrganize = bundle.organize.confirmOrganize
        saveProgress = bundle.playback.saveProgress
        resetOnUnwatch = bundle.playback.resetProgressOnUnwatch
        watchedThreshold = min(max(bundle.playback.watchedThreshold, 0.0), 1.0)
    }

    @ViewBuilder
    private func pathStatusPill(check: PathTestResult?, okLabel: String) -> some View {
        if let check {
            Text(check.ok ? okLabel : "✗ 异常")
                .font(.caption2.weight(.medium))
                .foregroundColor(check.ok ? ReelTheme.watched : ReelTheme.danger)
                .padding(.horizontal, 7)
                .padding(.vertical, 2)
                .background((check.ok ? ReelTheme.watched : ReelTheme.danger).opacity(0.16))
                .clipShape(Capsule())
        }
    }

    private func cardOutlineButton(_ title: String, icon: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(title, systemImage: icon)
                .font(.caption.weight(.medium))
                .frame(maxWidth: .infinity)
                .padding(.vertical, 7)
                .foregroundColor(ReelTheme.textPrimary)
                .overlay(
                    RoundedRectangle(cornerRadius: 8)
                        .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                )
        }
        .disabled(vm.settingsSaving)
    }

    private func infoLine(label: String, value: String) -> some View {
        HStack {
            Text(label)
                .font(.subheadline)
                .foregroundColor(ReelTheme.muted)
            Spacer()
            Text(value)
                .font(.subheadline)
                .foregroundColor(ReelTheme.textPrimary)
                .lineLimit(1)
        }
    }

    private func switchRow(title: String, subtitle: String, isOn: Binding<Bool>) -> some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.subheadline.weight(.medium))
                    .foregroundColor(ReelTheme.textPrimary)
                Text(subtitle)
                    .font(.caption2)
                    .foregroundColor(ReelTheme.muted)
            }
            Spacer()
            Toggle("", isOn: isOn)
                .labelsHidden()
                .tint(ReelTheme.accent)
        }
    }
}

// MARK: - Section Card

private struct SettingsSectionCard<Action: View, Content: View>: View {
    let title: String
    @ViewBuilder let action: () -> Action
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(title)
                    .font(.headline)
                    .foregroundColor(ReelTheme.textPrimary)
                Spacer()
                action()
            }
            content()
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(ReelTheme.surface)
        .cornerRadius(16)
    }
}
