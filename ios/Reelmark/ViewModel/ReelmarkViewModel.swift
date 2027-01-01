import Foundation
import SwiftUI

enum AppScreen: Equatable {
    case login
    case browse
    case player
    case settings
}

@MainActor
final class ReelmarkViewModel: ObservableObject {
    private let sessionStore: SessionStore
    private let repository: ReelmarkRepository
    private var toastTask: Task<Void, Never>?

    @Published var screen: AppScreen

    // Login state
    @Published var serverUrl: String
    @Published var username: String
    @Published var password: String = ""
    @Published var connectionHint: String = ""
    @Published var loginLoading: Bool = false
    @Published var loginError: String = ""

    // Browse state
    @Published var sources: [SourceStat] = []
    @Published var targets: [TargetInfo] = []
    @Published var selectedSourceId: String
    @Published var currentDir: String = ""
    @Published var breadcrumb: [String] = []
    @Published var dirs: [String] = []
    @Published var items: [MediaItem] = []
    @Published var totalItems: Int = 0
    @Published var currentPage: Int = 1
    @Published var loadingMore: Bool = false
    @Published var selectedIds: Set<Int64> = []
    @Published var batchBusy: Bool = false
    @Published var filter: String = ""
    @Published var sortField: String = "name"
    @Published var sortOrder: String = "asc"
    @Published var searchQuery: String = ""
    @Published var capabilities: Capabilities = Capabilities()
    @Published var browseLoading: Bool = false
    @Published var browseError: String = ""

    // Player state
    @Published var playerStartIndex: Int = 0
    @Published var playerCurrentIndex: Int = 0
    @Published var autoAdvanceOnRate: Bool
    @Published var playbackSpeed: Float = 1.0
    @Published var loopEnabled: Bool = false
    @Published var transcodeEnabled: Bool = false
    @Published var streamQuality: String = "orig"
    @Published var deletingMediaId: Int64? = nil
    private var lastTranscodeProfile: String = "720p"

    // Settings state
    @Published var serverSettings: SettingsResponse? = nil
    @Published var pathChecks: [String: PathTestResult] = [:]
    @Published var settingsLoading: Bool = false
    @Published var settingsSaving: Bool = false
    @Published var settingsError: String = ""
    @Published var toastMessage: String? = nil

    init(sessionStore: SessionStore = SessionStore()) {
        self.sessionStore = sessionStore
        let saved = sessionStore.load()
        self.repository = ReelmarkRepository(serverUrl: saved.serverUrl, initialToken: saved.token)
        self.screen = saved.isLoggedIn ? .browse : .login
        self.serverUrl = saved.serverUrl
        self.username = saved.username
        self.selectedSourceId = saved.lastSourceId
        self.autoAdvanceOnRate = saved.autoAdvanceOnRate
        self.transcodeEnabled = saved.transcodeEnabled
        self.streamQuality = saved.streamQuality
        self.lastTranscodeProfile = saved.lastTranscodeProfile

        if saved.isLoggedIn {
            bootstrapSession()
        }
    }

    var appVersion: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0.1.0"
    }

    func streamUrl(mediaId: Int64, quality: String? = nil) -> URL? {
        let q = quality ?? streamQuality
        if q == "orig" {
            return repository.streamUrl(mediaId: mediaId)
        }
        return repository.hlsUrl(mediaId: mediaId, profile: q)
    }

    func setTranscodeEnabled(_ enabled: Bool) {
        let targetQuality: String
        if enabled {
            targetQuality = (streamQuality == "1080p" || streamQuality == "720p" || streamQuality == "540p") ? streamQuality : lastTranscodeProfile
        } else {
            targetQuality = "orig"
        }
        setStreamQuality(targetQuality)
    }

    func setStreamQuality(_ quality: String) {
        let normalized = (quality == "1080p" || quality == "720p" || quality == "540p") ? quality : "orig"
        let enabled = normalized != "orig"
        if enabled {
            lastTranscodeProfile = normalized
        }
        transcodeEnabled = enabled
        streamQuality = normalized
        sessionStore.saveTranscodePreference(enabled: enabled, quality: normalized, lastProfile: lastTranscodeProfile)
        showToast(enabled ? "已切换：\(normalized) 实时转码" : "已切换：原画直连")
    }

    func stopHlsSession(mediaId: Int64, profile: String) {
        guard mediaId > 0, profile != "orig" else { return }
        Task {
            await repository.stopHls(mediaId: mediaId, profile: profile)
        }
    }

    func streamHeaders() -> [String: String] {
        repository.streamHeaders()
    }

    func showToast(_ message: String, durationSec: Double = 2.0) {
        toastTask?.cancel()
        toastMessage = message
        toastTask = Task {
            try? await Task.sleep(nanoseconds: UInt64(durationSec * 1_000_000_000))
            if !Task.isCancelled {
                toastMessage = nil
            }
        }
    }

    func clearToast() {
        toastTask?.cancel()
        toastMessage = nil
    }

    // MARK: - Auth

    private func bootstrapSession() {
        Task {
            browseLoading = true
            browseError = ""
            do {
                let me = try await repository.verifySession()
                capabilities = me.capabilities
                await loadSourcesAndBrowseAsync()
            } catch {
                if let apiErr = error as? ReelmarkAPIError, apiErr.isUnauthorized {
                    sessionStore.clearToken()
                    screen = .login
                    browseLoading = false
                    loginError = "登录已过期，请重新登录"
                } else {
                    browseLoading = false
                    browseError = "连接服务端失败：\(repository.formatError(error))"
                }
            }
        }
    }

    func testConnection() {
        let url = normalizeServerUrl(serverUrl)
        if url.isEmpty {
            loginError = "请填写服务器地址"
            return
        }
        Task {
            loginLoading = true
            loginError = ""
            connectionHint = "正在检测…"
            do {
                let info = try await repository.testConnection(targetUrl: url)
                serverUrl = url
                loginLoading = false
                connectionHint = "连接成功：\(info.name) \(info.version) (API \(info.apiVersion))"
            } catch {
                loginLoading = false
                connectionHint = ""
                loginError = "无法连接：\(repository.formatError(error))"
            }
        }
    }

    func login() {
        let url = normalizeServerUrl(serverUrl)
        let user = username.trimmingCharacters(in: .whitespacesAndNewlines)
        let pass = password
        if url.isEmpty || user.isEmpty || pass.isEmpty {
            loginError = "请填写服务器地址、用户名和密码"
            return
        }
        Task {
            loginLoading = true
            loginError = ""
            do {
                let res = try await repository.login(targetUrl: url, username: user, password: pass)
                sessionStore.saveLogin(serverUrl: url, username: user, token: res.token, expiresAt: res.expiresAt)
                serverUrl = url
                password = ""
                loginLoading = false
                loginError = ""
                screen = .browse
                if let me = try? await repository.verifySession() {
                    capabilities = me.capabilities
                }
                await loadSourcesAndBrowseAsync()
            } catch {
                loginLoading = false
                loginError = repository.formatError(error)
            }
        }
    }

    func logout() {
        sessionStore.clearToken()
        repository.updateSession(serverUrl: serverUrl, newToken: "")
        screen = .login
        sources = []
        targets = []
        items = []
        dirs = []
        selectedIds = []
        currentDir = ""
        breadcrumb = []
        browseError = ""
        loginError = ""
    }

    // MARK: - Browse

    func loadSourcesAndBrowse() {
        Task {
            await loadSourcesAndBrowseAsync()
        }
    }

    private func loadSourcesAndBrowseAsync() async {
        browseLoading = true
        browseError = ""
        let fetchedTargets = (try? await repository.listTargets()) ?? []
        do {
            let fetchedSources = try await repository.listSources()
            let enabled = fetchedSources.filter { $0.enabled }
            let pool = enabled.isEmpty ? fetchedSources : enabled
            let chosen = pool.first(where: { $0.id == selectedSourceId })
                ?? pool.first(where: { $0.total > 0 })
                ?? pool.first
            let sid = chosen?.id ?? ""
            if !sid.isEmpty {
                sessionStore.saveLastSource(sid)
            }
            sources = pool
            targets = fetchedTargets
            selectedSourceId = sid
            if !sid.isEmpty {
                await fetchBrowse(sourceId: sid, dir: currentDir)
            } else {
                browseLoading = false
                items = []
                dirs = []
            }
        } catch {
            handleAuthOrError(error)
        }
    }

    func selectSource(_ sourceId: String) {
        guard sourceId != selectedSourceId else { return }
        sessionStore.saveLastSource(sourceId)
        selectedSourceId = sourceId
        currentDir = ""
        breadcrumb = []
        selectedIds = []
        Task {
            await fetchBrowse(sourceId: sourceId, dir: "")
        }
    }

    func enterDirectory(_ dirPath: String) {
        let next = dirPath.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        currentDir = next
        selectedIds = []
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: next)
        }
    }

    func navigateToBreadcrumb(index: Int) {
        let next: String
        if index < 0 {
            next = ""
        } else if index < breadcrumb.count {
            next = breadcrumb[index].trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        } else {
            next = ""
        }
        currentDir = next
        selectedIds = []
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: next)
        }
    }

    @discardableResult
    func navigateUpDirectory() -> Bool {
        guard !currentDir.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return false }
        let parent = parentRelativePath(currentDir)
        currentDir = parent
        selectedIds = []
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: parent)
        }
        return true
    }

    func setFilter(_ nextFilter: String) {
        guard nextFilter != filter else { return }
        filter = nextFilter
        selectedIds = []
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: currentDir)
        }
    }

    func setSort(field: String, order: String) {
        guard field != sortField || order != sortOrder else { return }
        sortField = field
        sortOrder = order
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: currentDir)
        }
    }

    func submitSearch() {
        Task {
            await fetchBrowse(sourceId: selectedSourceId, dir: currentDir)
        }
    }

    func loadMoreBrowse() {
        guard !loadingMore, !browseLoading, items.count < totalItems, !selectedSourceId.isEmpty else { return }
        let nextPage = currentPage + 1
        Task {
            loadingMore = true
            do {
                let res = try await repository.browse(
                    sourceId: selectedSourceId,
                    path: currentDir,
                    query: searchQuery.trimmingCharacters(in: .whitespacesAndNewlines),
                    filter: filter,
                    sort: sortField,
                    order: sortOrder,
                    page: nextPage,
                    pageSize: 200
                )
                let seen = Set(items.map { $0.id })
                items.append(contentsOf: res.items.filter { !seen.contains($0.id) })
                totalItems = res.total
                currentPage = nextPage
                loadingMore = false
            } catch {
                loadingMore = false
                if let apiErr = error as? ReelmarkAPIError, apiErr.isUnauthorized {
                    handleAuthOrError(error)
                } else {
                    showToast("加载更多失败：\(repository.formatError(error))")
                }
            }
        }
    }

    func refreshBrowse() {
        loadSourcesAndBrowse()
    }

    private func fetchBrowse(sourceId: String, dir: String) async {
        browseLoading = true
        browseError = ""
        do {
            let res = try await repository.browse(
                sourceId: sourceId,
                path: dir,
                query: searchQuery.trimmingCharacters(in: .whitespacesAndNewlines),
                filter: filter,
                sort: sortField,
                order: sortOrder,
                page: 1,
                pageSize: 200
            )
            currentDir = res.dir
            breadcrumb = res.breadcrumb
            dirs = res.dirs
            items = res.items
            totalItems = res.total
            currentPage = 1
            browseLoading = false
            browseError = ""
        } catch {
            handleAuthOrError(error)
        }
    }

    private func handleAuthOrError(_ error: Error) {
        if let apiErr = error as? ReelmarkAPIError, apiErr.isUnauthorized {
            sessionStore.clearToken()
            screen = .login
            browseLoading = false
            loginError = "会话已失效，请重新登录"
            return
        }
        browseLoading = false
        browseError = repository.formatError(error)
    }

    // MARK: - Navigation

    func openPlayer(index: Int) {
        guard !items.isEmpty else { return }
        let clamped = min(max(index, 0), items.count - 1)
        playerStartIndex = clamped
        playerCurrentIndex = clamped
        screen = .player
    }

    func closePlayer() {
        screen = .browse
    }

    func openSettings() {
        screen = .settings
        loadSettings()
    }

    func closeSettings() {
        screen = .browse
        loadSourcesAndBrowse()
    }

    // MARK: - Settings

    func loadSettings() {
        Task {
            settingsLoading = true
            settingsError = ""
            do {
                let res = try await repository.getSettings()
                serverSettings = res
                settingsLoading = false
                settingsError = ""
                _ = await runPathChecksInternal(sources: res.config.sources, targets: res.config.targets)
            } catch {
                settingsLoading = false
                settingsError = "加载设置失败：\(repository.formatError(error))"
            }
        }
    }

    func testAllPaths() {
        guard let bundle = serverSettings?.config else { return }
        Task {
            let map = await runPathChecksInternal(sources: bundle.sources, targets: bundle.targets)
            let okCount = map.values.filter { $0.ok }.count
            showToast("路径检测完成：\(okCount)/\(map.count) 正常")
        }
    }

    private func runPathChecksInternal(
        sources: [SourceConfigDto],
        targets: [TargetConfigDto]
    ) async -> [String: PathTestResult] {
        let results = (try? await repository.testPaths(sources: sources, targets: targets)) ?? []
        var map: [String: PathTestResult] = [:]
        for r in results {
            map["\(r.kind):\(r.id)"] = r
        }
        pathChecks = map
        return map
    }

    func browseContainerDirs(root: String) async -> Result<DirBrowseResponse, Error> {
        do {
            let res = try await repository.browseDirs(root: root, sub: "")
            return .success(res)
        } catch {
            return .failure(error)
        }
    }

    func mkdirContainerDir(root: String, name: String) async -> Result<DirMkdirResponse, Error> {
        do {
            let res = try await repository.mkdirDir(root: root, name: name, sub: "")
            return .success(res)
        } catch {
            return .failure(error)
        }
    }

    func saveSource(originalId: String?, updated: SourceConfigDto) {
        guard let current = serverSettings?.config.sources, !settingsSaving else { return }
        let nextList: [SourceConfigDto]
        if let orig = originalId {
            nextList = current.map { $0.id == orig ? updated : $0 }
        } else {
            nextList = current + [updated]
        }
        Task {
            settingsSaving = true
            do {
                let res = try await repository.updateSources(nextList)
                settingsSaving = false
                showToast(res.scanTriggered ? "源路径已保存，正在后台自动扫描" : "源路径已保存并热生效")
                loadSettings()
            } catch {
                settingsSaving = false
                showToast("保存源路径失败：\(repository.formatError(error))")
            }
        }
    }

    func toggleSourceEnabled(sourceId: String, enabled: Bool) {
        guard var existing = serverSettings?.config.sources.first(where: { $0.id == sourceId }) else { return }
        existing.enabled = enabled
        saveSource(originalId: sourceId, updated: existing)
    }

    func deleteSource(sourceId: String) {
        guard let current = serverSettings?.config.sources, !settingsSaving else { return }
        let nextList = current.filter { $0.id != sourceId }
        Task {
            settingsSaving = true
            do {
                _ = try await repository.updateSources(nextList)
                settingsSaving = false
                showToast("已移除源路径")
                loadSettings()
            } catch {
                settingsSaving = false
                showToast("移除失败：\(repository.formatError(error))")
            }
        }
    }

    func saveTarget(originalId: String?, updated: TargetConfigDto) {
        guard let current = serverSettings?.config.targets, !settingsSaving else { return }
        let nextList: [TargetConfigDto]
        if let orig = originalId {
            nextList = current.map { $0.id == orig ? updated : $0 }
        } else {
            nextList = current + [updated]
        }
        Task {
            settingsSaving = true
            do {
                _ = try await repository.updateTargets(nextList)
                settingsSaving = false
                showToast("整理目标已保存并热生效")
                loadSettings()
            } catch {
                settingsSaving = false
                showToast("保存整理目标失败：\(repository.formatError(error))")
            }
        }
    }

    func deleteTarget(targetId: String) {
        guard let current = serverSettings?.config.targets, !settingsSaving else { return }
        let nextList = current.filter { $0.id != targetId }
        Task {
            settingsSaving = true
            do {
                _ = try await repository.updateTargets(nextList)
                settingsSaving = false
                showToast("已移除整理目标")
                loadSettings()
            } catch {
                settingsSaving = false
                showToast("移除失败：\(repository.formatError(error))")
            }
        }
    }

    func saveServerSettings(organize: OrganizeConfigDto, playback: PlaybackConfigDto) {
        guard !settingsSaving else { return }
        Task {
            settingsSaving = true
            do {
                _ = try await repository.updateSettings(organize: organize, playback: playback)
                if var cur = serverSettings {
                    cur.config.organize = organize
                    cur.config.playback = playback
                    serverSettings = cur
                }
                settingsSaving = false
                showToast("服务端设置已保存并热生效")
            } catch {
                settingsSaving = false
                showToast("保存失败：\(repository.formatError(error))")
            }
        }
    }

    func triggerScanAll() {
        Task {
            do {
                _ = try await repository.triggerScan(sourceId: "")
                showToast("已触发后台全库扫描")
            } catch {
                showToast("触发扫描失败：\(repository.formatError(error))")
            }
        }
    }

    func refreshToken() {
        Task {
            do {
                let res = try await repository.refreshToken(ttlDays: 30)
                sessionStore.saveLogin(serverUrl: serverUrl, username: username, token: res.token, expiresAt: res.expiresAt)
                showToast("登录凭证已续期 30 天")
            } catch {
                showToast("续期失败：\(repository.formatError(error))")
            }
        }
    }

    // MARK: - Player Actions

    func onPlayerPageChanged(_ index: Int) {
        playerCurrentIndex = index
    }

    func toggleAutoAdvanceOnRate() {
        autoAdvanceOnRate.toggle()
        sessionStore.saveAutoAdvanceOnRate(autoAdvanceOnRate)
        showToast(autoAdvanceOnRate ? "已开启：打分后自动切下一条" : "已关闭：打分后停留在当前视频", durationSec: 1.8)
    }

    func cyclePlaybackSpeed() {
        let speeds: [Float] = [1.0, 1.25, 1.5, 2.0, 0.75]
        let curIdx = speeds.firstIndex(where: { abs($0 - playbackSpeed) < 0.05 }) ?? 0
        let next = speeds[(curIdx + 1) % speeds.count]
        playbackSpeed = next
        let label = next.truncatingRemainder(dividingBy: 1) == 0
            ? String(format: "%.1fx", next)
            : String(format: "%gx", next)
        showToast("倍速 \(label)", durationSec: 1.5)
    }

    func toggleLoop() {
        loopEnabled.toggle()
        showToast(loopEnabled ? "单视频循环：开" : "单视频循环：关", durationSec: 1.5)
    }

    func rateMedia(item: MediaItem, stars: Int, onSaved: (() -> Void)? = nil) {
        let targetStars = (item.rating == stars && stars > 0) ? 0 : min(max(stars, 0), 5)
        var optimistic = item
        optimistic.rating = targetStars
        if targetStars > 0 {
            optimistic.watched = true
        }
        replaceItem(optimistic)
        showToast(targetStars > 0 ? "已评 \(targetStars)★" : "已清除评分", durationSec: 1.6)

        Task {
            do {
                let persisted = try await repository.rateMedia(item: item, stars: targetStars)
                replaceItem(persisted)
                if targetStars > 0 {
                    onSaved?()
                }
            } catch {
                replaceItem(item)
                showToast("评分保存失败：\(repository.formatError(error))")
            }
        }
    }

    func toggleWatched(item: MediaItem) {
        let next = !item.watched
        var optimistic = item
        optimistic.watched = next
        if !next {
            optimistic.position = 0.0
        }
        replaceItem(optimistic)
        showToast(next ? "已标为已看" : "已标为未看", durationSec: 1.6)

        Task {
            do {
                let persisted = try await repository.toggleWatched(item: item, watched: next)
                replaceItem(persisted)
            } catch {
                replaceItem(item)
                if let apiErr = error as? ReelmarkAPIError, apiErr.isUnauthorized {
                    handleAuthOrError(error)
                } else {
                    showToast("更新失败：\(repository.formatError(error))")
                }
            }
        }
    }

    func organizeSingleMedia(item: MediaItem, targetId: String) {
        guard !targetId.isEmpty, !batchBusy else { return }
        Task {
            batchBusy = true
            showToast("正在整理…", durationSec: 2.0)
            do {
                let batchId = try await repository.runOrganize(targetId: targetId, ids: [item.id])
                var batch = try await repository.getOrganizeBatch(batchId: batchId)
                var attempts = 0
                while batch.status == "running" && attempts < 180 {
                    try? await Task.sleep(nanoseconds: 500_000_000)
                    batch = try await repository.getOrganizeBatch(batchId: batchId)
                    attempts += 1
                }
                if batch.mode == "move" && batch.okCount > 0 {
                    let remaining = items.filter { $0.id != item.id }
                    items = remaining
                    totalItems = max(0, totalItems - 1)
                    if remaining.isEmpty {
                        playerCurrentIndex = 0
                        if screen == .player {
                            screen = .browse
                        }
                    } else {
                        playerCurrentIndex = min(max(playerCurrentIndex, 0), remaining.count - 1)
                    }
                }
                batchBusy = false
                showToast(batch.okCount > 0 ? "整理完成" : "整理失败（\(batch.failCount) 项失败）")
            } catch {
                batchBusy = false
                if let apiErr = error as? ReelmarkAPIError, apiErr.isUnauthorized {
                    handleAuthOrError(error)
                } else {
                    showToast("整理失败：\(repository.formatError(error))")
                }
            }
        }
    }

    func deleteMedia(item: MediaItem) {
        guard deletingMediaId != item.id else { return }
        deletingMediaId = item.id
        Task {
            do {
                try await repository.deleteMedia(mediaId: item.id)
                let remaining = items.filter { $0.id != item.id }
                items = remaining
                totalItems = max(0, totalItems - 1)
                selectedIds.remove(item.id)
                deletingMediaId = nil
                if remaining.isEmpty {
                    playerCurrentIndex = 0
                    if screen == .player {
                        screen = .browse
                    }
                } else {
                    playerCurrentIndex = min(max(playerCurrentIndex, 0), remaining.count - 1)
                }
                showToast("已删除", durationSec: 1.6)
            } catch {
                deletingMediaId = nil
                showToast("删除失败：\(repository.formatError(error))")
            }
        }
    }

    func updateOrgMeta(item: MediaItem, tag: String, title: String) {
        Task {
            do {
                let updated = try await repository.updateOrgMeta(item: item, tag: tag, title: title)
                replaceItem(updated)
                showToast("已保存分类与名称", durationSec: 1.8)
            } catch {
                showToast("保存失败：\(repository.formatError(error))")
            }
        }
    }

    func reportProgress(mediaId: Int64, positionSec: Double, durationSec: Double, ended: Bool = false, playing: Bool = false) {
        Task {
            if let watched = try? await repository.reportProgress(
                mediaId: mediaId,
                positionSec: positionSec,
                durationSec: durationSec,
                ended: ended,
                playing: playing
            ) {
                if let idx = items.firstIndex(where: { $0.id == mediaId }) {
                    items[idx].position = ended ? 0.0 : positionSec
                    items[idx].watched = items[idx].watched || watched
                    if durationSec > 0 {
                        items[idx].duration = durationSec
                    }
                }
            }
        }
    }

    func reportDuration(mediaId: Int64, durationSec: Double, width: Int, height: Int) {
        Task {
            await repository.reportDuration(mediaId: mediaId, durationSec: durationSec, width: width, height: height)
            if let idx = items.firstIndex(where: { $0.id == mediaId }) {
                if durationSec > 0 { items[idx].duration = durationSec }
                if width > 0 { items[idx].width = width }
                if height > 0 { items[idx].height = height }
            }
        }
    }

    // MARK: - Batch Actions

    func toggleSelect(_ mediaId: Int64) {
        if selectedIds.contains(mediaId) {
            selectedIds.remove(mediaId)
        } else {
            selectedIds.insert(mediaId)
        }
    }

    func selectAllVisible() {
        let allIds = Set(items.map { $0.id })
        if selectedIds.count == allIds.count && !allIds.isEmpty {
            selectedIds = []
        } else {
            selectedIds = allIds
        }
    }

    func clearSelection() {
        selectedIds = []
    }

    func batchMarkWatched(_ watched: Bool) {
        let ids = Array(selectedIds)
        guard !ids.isEmpty, !batchBusy else { return }
        Task {
            batchBusy = true
            do {
                let count = try await repository.batchSetWatched(ids: ids, watched: watched)
                let idSet = Set(ids)
                for i in items.indices where idSet.contains(items[i].id) {
                    items[i].watched = watched
                }
                selectedIds = []
                batchBusy = false
                showToast(watched ? "已将 \(count) 项标为已看" : "已将 \(count) 项标为未看")
            } catch {
                batchBusy = false
                showToast("批量更新失败：\(repository.formatError(error))")
            }
        }
    }

    func batchRateSelected(_ stars: Int) {
        let ids = Array(selectedIds)
        guard !ids.isEmpty, !batchBusy else { return }
        let clamped = min(max(stars, 0), 5)
        Task {
            batchBusy = true
            do {
                let count = try await repository.batchRate(ids: ids, stars: clamped)
                let idSet = Set(ids)
                for i in items.indices where idSet.contains(items[i].id) {
                    items[i].rating = clamped
                    if clamped > 0 {
                        items[i].watched = true
                    }
                }
                selectedIds = []
                batchBusy = false
                showToast(clamped > 0 ? "已将 \(count) 项评为 \(clamped)★" : "已清除 \(count) 项评分")
            } catch {
                batchBusy = false
                showToast("批量评分失败：\(repository.formatError(error))")
            }
        }
    }

    func batchOrganizeSelected(targetId: String) {
        let ids = Array(selectedIds)
        guard !ids.isEmpty, !targetId.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, !batchBusy else { return }
        Task {
            batchBusy = true
            showToast("正在整理 \(ids.count) 个文件…", durationSec: 3.0)
            do {
                let batchId = try await repository.runOrganize(targetId: targetId, ids: ids)
                var latest = try await repository.getOrganizeBatch(batchId: batchId)
                var polls = 0
                while latest.status == "running" && polls < 180 {
                    try? await Task.sleep(nanoseconds: 500_000_000)
                    latest = try await repository.getOrganizeBatch(batchId: batchId)
                    polls += 1
                }
                selectedIds = []
                batchBusy = false
                showToast("整理完成：\(latest.okCount) 成功，\(latest.failCount) 失败")
                if !selectedSourceId.isEmpty {
                    await fetchBrowse(sourceId: selectedSourceId, dir: currentDir)
                }
            } catch {
                batchBusy = false
                showToast("批量整理失败：\(repository.formatError(error))")
            }
        }
    }

    private func replaceItem(_ updated: MediaItem) {
        if let idx = items.firstIndex(where: { $0.id == updated.id }) {
            items[idx] = updated
        }
    }
}
