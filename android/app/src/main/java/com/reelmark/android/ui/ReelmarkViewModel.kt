package com.reelmark.android.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.reelmark.android.data.AppUpdater
import com.reelmark.android.data.InstallLaunchResult
import com.reelmark.android.data.ReelmarkRepository
import com.reelmark.android.data.UpdateManifest
import com.reelmark.android.data.api.SavedSession
import com.reelmark.android.data.api.SessionStore
import com.reelmark.android.data.model.Capabilities
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.data.model.MediaItem
import com.reelmark.android.data.model.OrganizeConfigDto
import com.reelmark.android.data.model.PathTestResult
import com.reelmark.android.data.model.PlaybackConfigDto
import com.reelmark.android.data.model.SettingsResponse
import com.reelmark.android.data.model.SourceConfigDto
import com.reelmark.android.data.model.SourceStat
import com.reelmark.android.data.model.TargetConfigDto
import com.reelmark.android.data.model.TargetInfo
import com.reelmark.android.data.model.normalizeServerUrl
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import retrofit2.HttpException

enum class AppScreen {
    LOGIN,
    BROWSE,
    PLAYER,
    SETTINGS,
}

data class ReelmarkUiState(
    val screen: AppScreen = AppScreen.LOGIN,
    // Login state
    val serverUrl: String = SavedSession.DEFAULT_SERVER_URL,
    val username: String = "admin",
    val password: String = "",
    val connectionHint: String = "",
    val loginLoading: Boolean = false,
    val loginError: String = "",
    // Browse state
    val sources: List<SourceStat> = emptyList(),
    val targets: List<TargetInfo> = emptyList(),
    val selectedSourceId: String = "",
    val currentDir: String = "",
    val breadcrumb: List<String> = emptyList(),
    val dirs: List<String> = emptyList(),
    val items: List<MediaItem> = emptyList(),
    val totalItems: Int = 0,
    val currentPage: Int = 1,
    val loadingMore: Boolean = false,
    val selectedIds: Set<Long> = emptySet(),
    val batchBusy: Boolean = false,
    val filter: String = "",
    val sortField: String = "name",
    val sortOrder: String = "asc",
    val searchQuery: String = "",
    val capabilities: Capabilities = Capabilities(),
    val browseLoading: Boolean = false,
    val browseError: String = "",
    // Player state
    val playerStartIndex: Int = 0,
    val playerCurrentIndex: Int = 0,
    val autoAdvanceOnRate: Boolean = false,
    val playbackSpeed: Float = 1.0f,
    val loopEnabled: Boolean = false,
    val transcodeEnabled: Boolean = false,
    val streamQuality: String = "orig",
    val deletingMediaId: Long? = null,
    // Settings state
    val serverSettings: SettingsResponse? = null,
    val pathChecks: Map<String, PathTestResult> = emptyMap(),
    val settingsLoading: Boolean = false,
    val settingsSaving: Boolean = false,
    val settingsError: String = "",
    // App self-update state
    val updateChecking: Boolean = false,
    val availableUpdate: UpdateManifest? = null,
    val showUpdateDialog: Boolean = false,
    val updateDownloading: Boolean = false,
    val updateProgress: Float = 0f,
    val downloadedApkPath: String? = null,
    val updateError: String = "",
    val toastMessage: String? = null,
)

class ReelmarkViewModel(
    application: Application,
) : AndroidViewModel(application) {
    private val sessionStore = SessionStore(application)
    private val saved = sessionStore.load()
    private val repository = ReelmarkRepository(saved.serverUrl, saved.token)

    private var lastTranscodeProfile: String = saved.lastTranscodeProfile

    private val _uiState =
        MutableStateFlow(
            ReelmarkUiState(
                screen = if (saved.isLoggedIn) AppScreen.BROWSE else AppScreen.LOGIN,
                serverUrl = saved.serverUrl,
                username = saved.username,
                selectedSourceId = saved.lastSourceId,
                autoAdvanceOnRate = saved.autoAdvanceOnRate,
                transcodeEnabled = saved.transcodeEnabled,
                streamQuality = saved.streamQuality,
            ),
        )
    val uiState: StateFlow<ReelmarkUiState> = _uiState.asStateFlow()

    val okHttpClient: OkHttpClient
        get() = repository.okHttpClient

    fun streamUrl(
        mediaId: Long,
        quality: String = _uiState.value.streamQuality,
    ): String =
        if (quality == "orig") {
            repository.streamUrl(mediaId)
        } else {
            repository.hlsUrl(mediaId, quality)
        }

    fun setTranscodeEnabled(enabled: Boolean) {
        val targetQuality =
            if (enabled) {
                val cur = _uiState.value.streamQuality
                if (cur == "1080p" || cur == "720p" || cur == "540p") cur else lastTranscodeProfile
            } else {
                "orig"
            }
        setStreamQuality(targetQuality)
    }

    fun setStreamQuality(quality: String) {
        val normalized =
            when (quality) {
                "1080p", "720p", "540p" -> quality
                else -> "orig"
            }
        val enabled = normalized != "orig"
        if (enabled) {
            lastTranscodeProfile = normalized
        }
        sessionStore.saveTranscodePreference(enabled, normalized, lastTranscodeProfile)
        val label = if (!enabled) "原画直连" else "$normalized 实时转码"
        _uiState.update {
            it.copy(
                transcodeEnabled = enabled,
                streamQuality = normalized,
                toastMessage = "已切换：$label",
            )
        }
    }

    fun stopHlsSession(
        mediaId: Long,
        profile: String,
    ) {
        if (mediaId <= 0L || profile == "orig") return
        viewModelScope.launch {
            repository.stopHls(mediaId, profile)
        }
    }

    init {
        if (saved.isLoggedIn) {
            bootstrapSession()
        }
        checkForUpdate(silent = true)
    }

    private fun bootstrapSession() {
        viewModelScope.launch {
            _uiState.update { it.copy(browseLoading = true, browseError = "") }
            runCatching { repository.verifySession() }
                .onSuccess { me ->
                    _uiState.update { it.copy(capabilities = me.capabilities) }
                    loadSourcesAndBrowse()
                }.onFailure { err ->
                    if (err is HttpException && err.code() == 401) {
                        sessionStore.clearToken()
                        _uiState.update {
                            it.copy(
                                screen = AppScreen.LOGIN,
                                browseLoading = false,
                                loginError = "登录已过期，请重新登录",
                            )
                        }
                    } else {
                        _uiState.update {
                            it.copy(
                                browseLoading = false,
                                browseError = "连接服务端失败：${repository.formatError(err)}",
                            )
                        }
                    }
                }
        }
    }

    fun updateServerUrl(value: String) {
        _uiState.update { it.copy(serverUrl = value, loginError = "", connectionHint = "") }
    }

    fun updateUsername(value: String) {
        _uiState.update { it.copy(username = value, loginError = "") }
    }

    fun updatePassword(value: String) {
        _uiState.update { it.copy(password = value, loginError = "") }
    }

    fun testConnection() {
        val url = normalizeServerUrl(_uiState.value.serverUrl)
        if (url.isBlank()) {
            _uiState.update { it.copy(loginError = "请填写服务器地址") }
            return
        }
        viewModelScope.launch {
            _uiState.update { it.copy(loginLoading = true, loginError = "", connectionHint = "正在检测…") }
            runCatching { repository.testConnection(url) }
                .onSuccess { info ->
                    _uiState.update {
                        it.copy(
                            serverUrl = url,
                            loginLoading = false,
                            connectionHint = "连接成功：${info.name} ${info.version} (API ${info.apiVersion})",
                        )
                    }
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            loginLoading = false,
                            connectionHint = "",
                            loginError = "无法连接：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun login() {
        val state = _uiState.value
        val url = normalizeServerUrl(state.serverUrl)
        val user = state.username.trim()
        val pass = state.password
        if (url.isBlank() || user.isBlank() || pass.isBlank()) {
            _uiState.update { it.copy(loginError = "请填写服务器地址、用户名和密码") }
            return
        }
        viewModelScope.launch {
            _uiState.update { it.copy(loginLoading = true, loginError = "") }
            runCatching { repository.login(url, user, pass) }
                .onSuccess { res ->
                    sessionStore.saveLogin(url, user, res.token, res.expiresAt)
                    _uiState.update {
                        it.copy(
                            screen = AppScreen.BROWSE,
                            serverUrl = url,
                            password = "",
                            loginLoading = false,
                            loginError = "",
                        )
                    }
                    runCatching { repository.verifySession() }.onSuccess { me ->
                        _uiState.update { it.copy(capabilities = me.capabilities) }
                    }
                    loadSourcesAndBrowse()
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            loginLoading = false,
                            loginError = repository.formatError(err),
                        )
                    }
                }
        }
    }

    fun logout() {
        sessionStore.clearToken()
        repository.updateSession(_uiState.value.serverUrl, "")
        _uiState.update {
            it.copy(
                screen = AppScreen.LOGIN,
                sources = emptyList(),
                targets = emptyList(),
                items = emptyList(),
                dirs = emptyList(),
                selectedIds = emptySet(),
                currentDir = "",
                breadcrumb = emptyList(),
                browseError = "",
                loginError = "",
            )
        }
    }

    fun loadSourcesAndBrowse() {
        viewModelScope.launch {
            _uiState.update { it.copy(browseLoading = true, browseError = "") }
            val targets = runCatching { repository.listTargets() }.getOrDefault(emptyList())
            runCatching { repository.listSources() }
                .onSuccess { sources ->
                    val enabled = sources.filter { it.enabled }.ifEmpty { sources }
                    val currentSelected = _uiState.value.selectedSourceId
                    val chosen =
                        enabled.firstOrNull { it.id == currentSelected }
                            ?: enabled.firstOrNull { it.total > 0 }
                            ?: enabled.firstOrNull()
                    val sourceId = chosen?.id.orEmpty()
                    if (sourceId.isNotBlank()) {
                        sessionStore.saveLastSource(sourceId)
                    }
                    _uiState.update {
                        it.copy(
                            sources = enabled,
                            targets = targets,
                            selectedSourceId = sourceId,
                        )
                    }
                    if (sourceId.isNotBlank()) {
                        fetchBrowse(sourceId = sourceId, dir = _uiState.value.currentDir)
                    } else {
                        _uiState.update { it.copy(browseLoading = false, items = emptyList(), dirs = emptyList()) }
                    }
                }.onFailure { err ->
                    handleAuthOrError(err)
                }
        }
    }

    fun selectSource(sourceId: String) {
        if (sourceId == _uiState.value.selectedSourceId) return
        sessionStore.saveLastSource(sourceId)
        _uiState.update { it.copy(selectedSourceId = sourceId, currentDir = "", breadcrumb = emptyList(), selectedIds = emptySet()) }
        viewModelScope.launch { fetchBrowse(sourceId = sourceId, dir = "") }
    }

    fun enterDirectory(dirPath: String) {
        // Backend /api/v1/browse returns full source-relative paths in dirs[] (e.g. "tags/口").
        val next = dirPath.trim('/')
        _uiState.update { it.copy(currentDir = next, selectedIds = emptySet()) }
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = next) }
    }

    fun navigateToBreadcrumb(index: Int) {
        // Backend /api/v1/browse returns cumulative paths in breadcrumb[] (e.g. ["tags", "tags/口"]).
        val next =
            if (index < 0) {
                ""
            } else {
                _uiState.value.breadcrumb
                    .getOrNull(index)
                    .orEmpty()
                    .trim('/')
            }
        _uiState.update { it.copy(currentDir = next, selectedIds = emptySet()) }
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = next) }
    }

    fun navigateUpDirectory(): Boolean {
        val cur = _uiState.value.currentDir
        if (cur.isBlank()) return false
        val parent = cur.substringBeforeLast('/', "")
        _uiState.update { it.copy(currentDir = parent, selectedIds = emptySet()) }
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = parent) }
        return true
    }

    fun setFilter(filter: String) {
        if (filter == _uiState.value.filter) return
        _uiState.update { it.copy(filter = filter, selectedIds = emptySet()) }
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = _uiState.value.currentDir) }
    }

    fun setSort(
        sortField: String,
        sortOrder: String,
    ) {
        if (sortField == _uiState.value.sortField && sortOrder == _uiState.value.sortOrder) return
        _uiState.update { it.copy(sortField = sortField, sortOrder = sortOrder) }
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = _uiState.value.currentDir) }
    }

    fun setSearchQuery(query: String) {
        _uiState.update { it.copy(searchQuery = query) }
    }

    fun submitSearch() {
        viewModelScope.launch { fetchBrowse(sourceId = _uiState.value.selectedSourceId, dir = _uiState.value.currentDir) }
    }

    fun loadMoreBrowse() {
        val state = _uiState.value
        if (state.loadingMore || state.browseLoading || state.items.size >= state.totalItems || state.selectedSourceId.isBlank()) return
        val nextPage = state.currentPage + 1
        viewModelScope.launch {
            _uiState.update { it.copy(loadingMore = true) }
            runCatching {
                repository.browse(
                    sourceId = state.selectedSourceId,
                    path = state.currentDir,
                    query = state.searchQuery.trim(),
                    filter = state.filter,
                    sort = state.sortField,
                    order = state.sortOrder,
                    page = nextPage,
                    pageSize = 200,
                )
            }.onSuccess { res ->
                _uiState.update { cur ->
                    val seen = cur.items.map { it.id }.toSet()
                    val appended = cur.items + res.items.filterNot { it.id in seen }
                    cur.copy(
                        items = appended,
                        totalItems = res.total,
                        currentPage = nextPage,
                        loadingMore = false,
                    )
                }
            }.onFailure { err ->
                _uiState.update { it.copy(loadingMore = false, toastMessage = "加载更多失败：${repository.formatError(err)}") }
                if (err is HttpException && err.code() == 401) handleAuthOrError(err)
            }
        }
    }

    fun refreshBrowse() {
        loadSourcesAndBrowse()
    }

    private suspend fun fetchBrowse(
        sourceId: String,
        dir: String,
    ) {
        val state = _uiState.value
        _uiState.update { it.copy(browseLoading = true, browseError = "") }
        runCatching {
            repository.browse(
                sourceId = sourceId,
                path = dir,
                query = state.searchQuery.trim(),
                filter = state.filter,
                sort = state.sortField,
                order = state.sortOrder,
                page = 1,
                pageSize = 200,
            )
        }.onSuccess { res ->
            _uiState.update {
                it.copy(
                    currentDir = res.dir,
                    breadcrumb = res.breadcrumb,
                    dirs = res.dirs,
                    items = res.items,
                    totalItems = res.total,
                    currentPage = 1,
                    browseLoading = false,
                    browseError = "",
                )
            }
        }.onFailure { err ->
            handleAuthOrError(err)
        }
    }

    private fun handleAuthOrError(err: Throwable) {
        if (err is HttpException && err.code() == 401) {
            sessionStore.clearToken()
            _uiState.update {
                it.copy(
                    screen = AppScreen.LOGIN,
                    browseLoading = false,
                    loginError = "会话已失效，请重新登录",
                )
            }
            return
        }
        _uiState.update {
            it.copy(
                browseLoading = false,
                browseError = repository.formatError(err),
            )
        }
    }

    fun openPlayer(index: Int) {
        val list = _uiState.value.items
        if (list.isEmpty()) return
        val clamped = index.coerceIn(0, list.lastIndex)
        _uiState.update {
            it.copy(
                screen = AppScreen.PLAYER,
                playerStartIndex = clamped,
                playerCurrentIndex = clamped,
            )
        }
    }

    fun closePlayer() {
        _uiState.update { it.copy(screen = AppScreen.BROWSE) }
    }

    fun openSettings() {
        _uiState.update { it.copy(screen = AppScreen.SETTINGS) }
        loadSettings()
    }

    fun closeSettings() {
        _uiState.update { it.copy(screen = AppScreen.BROWSE) }
        loadSourcesAndBrowse()
    }

    fun loadSettings() {
        viewModelScope.launch {
            _uiState.update { it.copy(settingsLoading = true, settingsError = "") }
            runCatching { repository.getSettings() }
                .onSuccess { res ->
                    _uiState.update {
                        it.copy(
                            serverSettings = res,
                            settingsLoading = false,
                            settingsError = "",
                        )
                    }
                    runPathChecksInternal(res.config.sources, res.config.targets)
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsLoading = false,
                            settingsError = "加载设置失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun testAllPaths() {
        val bundle = _uiState.value.serverSettings?.config ?: return
        viewModelScope.launch {
            val map = runPathChecksInternal(bundle.sources, bundle.targets)
            val ok = map.values.count { it.ok }
            _uiState.update { it.copy(toastMessage = "路径检测完成：$ok/${map.size} 正常") }
        }
    }

    private suspend fun runPathChecksInternal(
        sources: List<SourceConfigDto>,
        targets: List<TargetConfigDto>,
    ): Map<String, PathTestResult> {
        val results = runCatching { repository.testPaths(sources, targets) }.getOrDefault(emptyList())
        val map = results.associateBy { "${it.kind}:${it.id}" }
        _uiState.update { it.copy(pathChecks = map) }
        return map
    }

    suspend fun browseContainerDirs(root: String): Result<DirBrowseResponse> =
        runCatching { repository.browseDirs(root = root, sub = "") }
            .recoverCatching { throw IllegalStateException(repository.formatError(it)) }

    suspend fun mkdirContainerDir(
        root: String,
        name: String,
    ): Result<DirMkdirResponse> =
        runCatching { repository.mkdirDir(root = root, name = name, sub = "") }
            .recoverCatching { throw IllegalStateException(repository.formatError(it)) }

    fun saveSource(
        originalId: String?,
        updated: SourceConfigDto,
    ) {
        val current =
            _uiState.value.serverSettings
                ?.config
                ?.sources ?: return
        if (_uiState.value.settingsSaving) return
        val nextList =
            if (originalId == null) {
                current + updated
            } else {
                current.map { if (it.id == originalId) updated else it }
            }
        viewModelScope.launch {
            _uiState.update { it.copy(settingsSaving = true) }
            runCatching { repository.updateSources(nextList) }
                .onSuccess { res ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = if (res.scanTriggered) "源路径已保存，正在后台自动扫描" else "源路径已保存并热生效",
                        )
                    }
                    loadSettings()
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = "保存源路径失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun toggleSourceEnabled(
        sourceId: String,
        enabled: Boolean,
    ) {
        val existing =
            _uiState.value.serverSettings
                ?.config
                ?.sources
                ?.firstOrNull { it.id == sourceId } ?: return
        saveSource(originalId = sourceId, updated = existing.copy(enabled = enabled))
    }

    fun deleteSource(sourceId: String) {
        val current =
            _uiState.value.serverSettings
                ?.config
                ?.sources ?: return
        if (_uiState.value.settingsSaving) return
        val nextList = current.filterNot { it.id == sourceId }
        viewModelScope.launch {
            _uiState.update { it.copy(settingsSaving = true) }
            runCatching { repository.updateSources(nextList) }
                .onSuccess {
                    _uiState.update { it.copy(settingsSaving = false, toastMessage = "已移除源路径") }
                    loadSettings()
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = "移除失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun saveTarget(
        originalId: String?,
        updated: TargetConfigDto,
    ) {
        val current =
            _uiState.value.serverSettings
                ?.config
                ?.targets ?: return
        if (_uiState.value.settingsSaving) return
        val nextList =
            if (originalId == null) {
                current + updated
            } else {
                current.map { if (it.id == originalId) updated else it }
            }
        viewModelScope.launch {
            _uiState.update { it.copy(settingsSaving = true) }
            runCatching { repository.updateTargets(nextList) }
                .onSuccess {
                    _uiState.update { it.copy(settingsSaving = false, toastMessage = "整理目标已保存并热生效") }
                    loadSettings()
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = "保存整理目标失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun deleteTarget(targetId: String) {
        val current =
            _uiState.value.serverSettings
                ?.config
                ?.targets ?: return
        if (_uiState.value.settingsSaving) return
        val nextList = current.filterNot { it.id == targetId }
        viewModelScope.launch {
            _uiState.update { it.copy(settingsSaving = true) }
            runCatching { repository.updateTargets(nextList) }
                .onSuccess {
                    _uiState.update { it.copy(settingsSaving = false, toastMessage = "已移除整理目标") }
                    loadSettings()
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = "移除失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun saveServerSettings(
        organize: OrganizeConfigDto,
        playback: PlaybackConfigDto,
    ) {
        if (_uiState.value.settingsSaving) return
        viewModelScope.launch {
            _uiState.update { it.copy(settingsSaving = true) }
            runCatching { repository.updateSettings(organize, playback) }
                .onSuccess {
                    _uiState.update { state ->
                        val nextBundle =
                            state.serverSettings?.let { cur ->
                                cur.copy(config = cur.config.copy(organize = organize, playback = playback))
                            }
                        state.copy(
                            serverSettings = nextBundle,
                            settingsSaving = false,
                            toastMessage = "服务端设置已保存并热生效",
                        )
                    }
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            settingsSaving = false,
                            toastMessage = "保存失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun triggerScanAll() {
        viewModelScope.launch {
            runCatching { repository.triggerScan("") }
                .onSuccess {
                    _uiState.update { it.copy(toastMessage = "已触发后台全库扫描") }
                }.onFailure { err ->
                    _uiState.update { it.copy(toastMessage = "触发扫描失败：${repository.formatError(err)}") }
                }
        }
    }

    fun refreshToken() {
        viewModelScope.launch {
            runCatching { repository.refreshToken(30) }
                .onSuccess { res ->
                    sessionStore.saveLogin(_uiState.value.serverUrl, _uiState.value.username, res.token, res.expiresAt)
                    _uiState.update { it.copy(toastMessage = "登录凭证已续期 30 天") }
                }.onFailure { err ->
                    _uiState.update { it.copy(toastMessage = "续期失败：${repository.formatError(err)}") }
                }
        }
    }

    fun onPlayerPageChanged(index: Int) {
        _uiState.update { it.copy(playerCurrentIndex = index) }
    }

    fun toggleAutoAdvanceOnRate() {
        val next = !_uiState.value.autoAdvanceOnRate
        sessionStore.saveAutoAdvanceOnRate(next)
        _uiState.update {
            it.copy(
                autoAdvanceOnRate = next,
                toastMessage = if (next) "已开启：打分后自动切下一条" else "已关闭：打分后停留在当前视频",
            )
        }
    }

    fun cyclePlaybackSpeed() {
        val speeds = listOf(1.0f, 1.25f, 1.5f, 2.0f, 0.75f)
        val cur = _uiState.value.playbackSpeed
        val nextIdx = (speeds.indexOfFirst { kotlin.math.abs(it - cur) < 0.05f } + 1) % speeds.size
        val next = speeds[nextIdx]
        _uiState.update { it.copy(playbackSpeed = next, toastMessage = "倍速 ${next}x") }
    }

    fun toggleLoop() {
        val next = !_uiState.value.loopEnabled
        _uiState.update {
            it.copy(
                loopEnabled = next,
                toastMessage = if (next) "单视频循环：开" else "单视频循环：关",
            )
        }
    }

    fun rateMedia(
        item: MediaItem,
        stars: Int,
        onSaved: (() -> Unit)? = null,
    ) {
        val targetStars = if (item.rating == stars && stars > 0) 0 else stars.coerceIn(0, 5)
        val optimistic =
            if (targetStars > 0) {
                item.copy(rating = targetStars, watched = true)
            } else {
                item.copy(rating = 0)
            }
        replaceItem(optimistic)
        val label = if (targetStars > 0) "已评 $targetStars★" else "已清除评分"
        _uiState.update { it.copy(toastMessage = label) }

        viewModelScope.launch {
            runCatching { repository.rateMedia(item, targetStars) }
                .onSuccess { persisted ->
                    replaceItem(persisted)
                    if (targetStars > 0) {
                        onSaved?.invoke()
                    }
                }.onFailure { err ->
                    replaceItem(item)
                    _uiState.update { it.copy(toastMessage = "评分保存失败：${repository.formatError(err)}") }
                }
        }
    }

    fun toggleWatched(item: MediaItem) {
        val next = !item.watched
        replaceItem(item.copy(watched = next, position = if (next) item.position else 0.0))
        _uiState.update { it.copy(toastMessage = if (next) "已标为已看" else "已标为未看") }
        viewModelScope.launch {
            runCatching { repository.toggleWatched(item, next) }
                .onSuccess { replaceItem(it) }
                .onFailure { err ->
                    replaceItem(item)
                    if (err is HttpException && err.code() == 401) {
                        handleAuthOrError(err)
                    } else {
                        _uiState.update { it.copy(toastMessage = "更新失败：${repository.formatError(err)}") }
                    }
                }
        }
    }

    fun organizeSingleMedia(
        item: MediaItem,
        targetId: String,
    ) {
        if (targetId.isBlank() || _uiState.value.batchBusy) return
        viewModelScope.launch {
            _uiState.update { it.copy(batchBusy = true, toastMessage = "正在整理…") }
            runCatching {
                val batchId = repository.runOrganize(targetId = targetId, ids = listOf(item.id))
                var batch = repository.getOrganizeBatch(batchId)
                var attempts = 0
                while (batch.status == "running" && attempts < 180) {
                    delay(500L)
                    batch = repository.getOrganizeBatch(batchId)
                    attempts++
                }
                batch
            }.onSuccess { batch ->
                _uiState.update { state ->
                    val remaining =
                        if (batch.mode == "move" &&
                            batch.okCount > 0
                        ) {
                            state.items.filterNot { it.id == item.id }
                        } else {
                            state.items
                        }
                    val nextScreen = if (remaining.isEmpty() && state.screen == AppScreen.PLAYER) AppScreen.BROWSE else state.screen
                    val nextIdx = if (remaining.isEmpty()) 0 else state.playerCurrentIndex.coerceIn(0, remaining.lastIndex)
                    state.copy(
                        screen = nextScreen,
                        items = remaining,
                        totalItems =
                            if (batch.mode == "move" &&
                                batch.okCount > 0
                            ) {
                                (state.totalItems - 1).coerceAtLeast(0)
                            } else {
                                state.totalItems
                            },
                        playerCurrentIndex = nextIdx,
                        batchBusy = false,
                        toastMessage = if (batch.okCount > 0) "整理完成" else "整理失败（${batch.failCount} 项失败）",
                    )
                }
            }.onFailure { err ->
                _uiState.update { it.copy(batchBusy = false, toastMessage = "整理失败：${repository.formatError(err)}") }
                if (err is HttpException && err.code() == 401) handleAuthOrError(err)
            }
        }
    }

    fun deleteMedia(item: MediaItem) {
        if (_uiState.value.deletingMediaId == item.id) return
        _uiState.update { it.copy(deletingMediaId = item.id) }
        viewModelScope.launch {
            runCatching { repository.deleteMedia(item.id) }
                .onSuccess {
                    _uiState.update { state ->
                        val remaining = state.items.filterNot { it.id == item.id }
                        val nextScreen = if (remaining.isEmpty() && state.screen == AppScreen.PLAYER) AppScreen.BROWSE else state.screen
                        val nextIdx = if (remaining.isEmpty()) 0 else state.playerCurrentIndex.coerceIn(0, remaining.lastIndex)
                        state.copy(
                            screen = nextScreen,
                            items = remaining,
                            totalItems = (state.totalItems - 1).coerceAtLeast(0),
                            selectedIds = state.selectedIds - item.id,
                            playerCurrentIndex = nextIdx,
                            deletingMediaId = null,
                            toastMessage = "已删除",
                        )
                    }
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            deletingMediaId = null,
                            toastMessage = "删除失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun updateOrgMeta(
        item: MediaItem,
        tag: String,
        title: String,
    ) {
        viewModelScope.launch {
            runCatching { repository.updateOrgMeta(item, tag, title) }
                .onSuccess { updated ->
                    replaceItem(updated)
                    _uiState.update { it.copy(toastMessage = "已保存分类与名称") }
                }.onFailure { err ->
                    _uiState.update { it.copy(toastMessage = "保存失败：${repository.formatError(err)}") }
                }
        }
    }

    fun reportProgress(
        mediaId: Long,
        positionSec: Double,
        durationSec: Double,
        ended: Boolean = false,
        playing: Boolean = false,
    ) {
        viewModelScope.launch {
            runCatching { repository.reportProgress(mediaId, positionSec, durationSec, ended, playing) }
                .onSuccess { watched ->
                    _uiState.update { state ->
                        val updatedItems =
                            state.items.map {
                                if (it.id == mediaId) {
                                    it.copy(
                                        position = if (ended) 0.0 else positionSec,
                                        watched = it.watched || watched,
                                        duration = if (durationSec > 0) durationSec else it.duration,
                                    )
                                } else {
                                    it
                                }
                            }
                        state.copy(items = updatedItems)
                    }
                }
        }
    }

    fun reportDuration(
        mediaId: Long,
        durationSec: Double,
        width: Int,
        height: Int,
    ) {
        viewModelScope.launch {
            repository.reportDuration(mediaId, durationSec, width, height)
            _uiState.update { state ->
                val updatedItems =
                    state.items.map {
                        if (it.id == mediaId) {
                            it.copy(
                                duration = if (durationSec > 0) durationSec else it.duration,
                                width = if (width > 0) width else it.width,
                                height = if (height > 0) height else it.height,
                            )
                        } else {
                            it
                        }
                    }
                state.copy(items = updatedItems)
            }
        }
    }

    fun toggleSelect(mediaId: Long) {
        _uiState.update { state ->
            val next =
                if (mediaId in state.selectedIds) {
                    state.selectedIds - mediaId
                } else {
                    state.selectedIds + mediaId
                }
            state.copy(selectedIds = next)
        }
    }

    fun selectAllVisible() {
        _uiState.update { state ->
            val allIds = state.items.map { it.id }.toSet()
            val next = if (state.selectedIds.size == allIds.size && allIds.isNotEmpty()) emptySet() else allIds
            state.copy(selectedIds = next)
        }
    }

    fun clearSelection() {
        _uiState.update { it.copy(selectedIds = emptySet()) }
    }

    fun batchMarkWatched(watched: Boolean) {
        val ids = _uiState.value.selectedIds.toList()
        if (ids.isEmpty() || _uiState.value.batchBusy) return
        viewModelScope.launch {
            _uiState.update { it.copy(batchBusy = true) }
            runCatching { repository.batchSetWatched(ids, watched) }
                .onSuccess { count ->
                    val idSet = ids.toSet()
                    _uiState.update { state ->
                        state.copy(
                            items = state.items.map { if (it.id in idSet) it.copy(watched = watched) else it },
                            selectedIds = emptySet(),
                            batchBusy = false,
                            toastMessage = if (watched) "已将 $count 项标为已看" else "已将 $count 项标为未看",
                        )
                    }
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            batchBusy = false,
                            toastMessage = "批量更新失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun batchRateSelected(stars: Int) {
        val ids = _uiState.value.selectedIds.toList()
        if (ids.isEmpty() || _uiState.value.batchBusy) return
        val clamped = stars.coerceIn(0, 5)
        viewModelScope.launch {
            _uiState.update { it.copy(batchBusy = true) }
            runCatching { repository.batchRate(ids, clamped) }
                .onSuccess { count ->
                    val idSet = ids.toSet()
                    _uiState.update { state ->
                        state.copy(
                            items =
                                state.items.map { item ->
                                    if (item.id in idSet) {
                                        item.copy(
                                            rating = clamped,
                                            watched = if (clamped > 0) true else item.watched,
                                        )
                                    } else {
                                        item
                                    }
                                },
                            selectedIds = emptySet(),
                            batchBusy = false,
                            toastMessage = if (clamped > 0) "已将 $count 项评为 $clamped★" else "已清除 $count 项评分",
                        )
                    }
                }.onFailure { err ->
                    _uiState.update {
                        it.copy(
                            batchBusy = false,
                            toastMessage = "批量评分失败：${repository.formatError(err)}",
                        )
                    }
                }
        }
    }

    fun batchOrganizeSelected(targetId: String) {
        val ids = _uiState.value.selectedIds.toList()
        if (ids.isEmpty() || targetId.isBlank() || _uiState.value.batchBusy) return
        viewModelScope.launch {
            _uiState.update { it.copy(batchBusy = true, toastMessage = "正在整理 ${ids.size} 个文件…") }
            runCatching {
                val batchId = repository.runOrganize(targetId = targetId, ids = ids)
                var latest = repository.getOrganizeBatch(batchId)
                var polls = 0
                while (latest.status == "running" && polls < 180) {
                    delay(500L)
                    latest = repository.getOrganizeBatch(batchId)
                    polls++
                }
                latest
            }.onSuccess { batch ->
                _uiState.update {
                    it.copy(
                        selectedIds = emptySet(),
                        batchBusy = false,
                        toastMessage = "整理完成：${batch.okCount} 成功，${batch.failCount} 失败",
                    )
                }
                val sid = _uiState.value.selectedSourceId
                if (sid.isNotBlank()) {
                    fetchBrowse(sourceId = sid, dir = _uiState.value.currentDir)
                }
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        batchBusy = false,
                        toastMessage = "批量整理失败：${repository.formatError(err)}",
                    )
                }
            }
        }
    }

    fun checkForUpdate(silent: Boolean = false) {
        if (_uiState.value.updateChecking || _uiState.value.updateDownloading) return
        viewModelScope.launch {
            _uiState.update { it.copy(updateChecking = true, updateError = "") }
            runCatching { AppUpdater.checkUpdate() }
                .onSuccess { manifest ->
                    if (manifest != null) {
                        _uiState.update {
                            it.copy(
                                updateChecking = false,
                                availableUpdate = manifest,
                                showUpdateDialog = true,
                                downloadedApkPath = null,
                                updateProgress = 0f,
                            )
                        }
                    } else {
                        _uiState.update {
                            it.copy(
                                updateChecking = false,
                                availableUpdate = null,
                                showUpdateDialog = false,
                                toastMessage = if (silent) it.toastMessage else "当前已是最新版本",
                            )
                        }
                    }
                }.onFailure { err ->
                    val msg = err.message ?: "检查更新失败"
                    _uiState.update {
                        it.copy(
                            updateChecking = false,
                            updateError = if (silent) "" else msg,
                            toastMessage = if (silent) it.toastMessage else msg,
                        )
                    }
                }
        }
    }

    fun openUpdateDialog() {
        if (_uiState.value.availableUpdate != null) {
            _uiState.update { it.copy(showUpdateDialog = true, updateError = "") }
        } else {
            checkForUpdate(silent = false)
        }
    }

    fun dismissUpdateDialog() {
        if (!_uiState.value.updateDownloading) {
            _uiState.update { it.copy(showUpdateDialog = false) }
        }
    }

    fun downloadAndInstallUpdate() {
        val manifest = _uiState.value.availableUpdate ?: return
        if (_uiState.value.updateDownloading) return

        val existingPath = _uiState.value.downloadedApkPath
        if (!existingPath.isNullOrBlank()) {
            val file = java.io.File(existingPath)
            if (file.exists()) {
                launchApkInstaller(file)
                return
            }
        }

        viewModelScope.launch {
            _uiState.update {
                it.copy(
                    updateDownloading = true,
                    updateProgress = 0f,
                    updateError = "",
                )
            }
            runCatching {
                AppUpdater.downloadApk(
                    context = getApplication(),
                    manifest = manifest,
                    onProgress = { progress ->
                        _uiState.update { it.copy(updateProgress = progress) }
                    },
                )
            }.onSuccess { apkFile ->
                _uiState.update {
                    it.copy(
                        updateDownloading = false,
                        updateProgress = 1f,
                        downloadedApkPath = apkFile.absolutePath,
                    )
                }
                launchApkInstaller(apkFile)
            }.onFailure { err ->
                val msg = err.message ?: "下载更新失败"
                _uiState.update {
                    it.copy(
                        updateDownloading = false,
                        updateError = msg,
                        toastMessage = msg,
                    )
                }
            }
        }
    }

    private fun launchApkInstaller(apkFile: java.io.File) {
        runCatching { AppUpdater.installApk(getApplication(), apkFile) }
            .onSuccess { result ->
                if (result == InstallLaunchResult.NEED_PERMISSION) {
                    _uiState.update {
                        it.copy(toastMessage = "请允许安装未知应用，返回后再次点击「立即安装」")
                    }
                }
            }.onFailure { err ->
                val msg = "调起安装失败：${err.message ?: "未知错误"}"
                _uiState.update { it.copy(updateError = msg, toastMessage = msg) }
            }
    }

    fun clearToast() {
        _uiState.update { it.copy(toastMessage = null) }
    }

    private fun replaceItem(updated: MediaItem) {
        _uiState.update { state ->
            state.copy(items = state.items.map { if (it.id == updated.id) updated else it })
        }
    }
}
