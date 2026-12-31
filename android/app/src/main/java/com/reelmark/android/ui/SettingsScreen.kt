package com.reelmark.android.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableDoubleStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.reelmark.android.BuildConfig
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.data.model.OrganizeConfigDto
import com.reelmark.android.data.model.PathTestResult
import com.reelmark.android.data.model.PlaybackConfigDto
import com.reelmark.android.data.model.SourceConfigDto
import com.reelmark.android.data.model.TargetConfigDto
import com.reelmark.android.ui.theme.ReelAccent
import com.reelmark.android.ui.theme.ReelBackground
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelMuted
import com.reelmark.android.ui.theme.ReelSurface
import com.reelmark.android.ui.theme.ReelSurfaceVariant
import com.reelmark.android.ui.theme.ReelWatched
import kotlinx.coroutines.delay
import kotlin.math.roundToInt

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    state: ReelmarkUiState,
    onBack: () -> Unit,
    onReloadSettings: () -> Unit,
    onTestAllPaths: () -> Unit,
    onToggleAutoAdvance: () -> Unit,
    onToggleLoop: () -> Unit,
    onToggleTranscode: (Boolean) -> Unit,
    onSetQuality: (String) -> Unit,
    onRefreshToken: () -> Unit,
    onTriggerScanAll: () -> Unit,
    onSaveSource: (originalId: String?, updated: SourceConfigDto) -> Unit,
    onToggleSourceEnabled: (String, Boolean) -> Unit,
    onDeleteSource: (String) -> Unit,
    onSaveTarget: (originalId: String?, updated: TargetConfigDto) -> Unit,
    onDeleteTarget: (String) -> Unit,
    onBrowseDirs: suspend (String) -> Result<DirBrowseResponse>,
    onMkdirDir: suspend (String, String) -> Result<DirMkdirResponse>,
    onSaveServerSettings: (OrganizeConfigDto, PlaybackConfigDto) -> Unit,
    onCheckUpdate: () -> Unit,
    onDownloadInstallUpdate: () -> Unit,
    onLogout: () -> Unit,
    onClearToast: () -> Unit,
) {
    BackHandler { onBack() }

    LaunchedEffect(state.toastMessage) {
        if (state.toastMessage != null) {
            delay(2200L)
            onClearToast()
        }
    }

    val bundle = state.serverSettings?.config
    val hostPaths = state.serverSettings?.hostPaths.orEmpty()

    var defaultTarget by remember(bundle) { mutableStateOf(bundle?.organize?.defaultTarget.orEmpty()) }
    var requireWatched by remember(bundle) { mutableStateOf(bundle?.organize?.requireWatched ?: true) }
    var keepInList by remember(bundle) { mutableStateOf(bundle?.organize?.keepOrganizedInList ?: true) }
    var confirmOrganize by remember(bundle) { mutableStateOf(bundle?.organize?.confirmOrganize ?: true) }
    var saveProgress by remember(bundle) { mutableStateOf(bundle?.playback?.saveProgress ?: true) }
    var resetOnUnwatch by remember(bundle) { mutableStateOf(bundle?.playback?.resetProgressOnUnwatch ?: true) }
    var watchedThreshold by remember(bundle) { mutableDoubleStateOf(bundle?.playback?.watchedThreshold ?: 0.9) }

    // Dialog states for source/target CRUD and direct folder picking
    var editingSource by remember { mutableStateOf<SourceConfigDto?>(null) }
    var addingSource by remember { mutableStateOf(false) }
    var pickingDirForSource by remember { mutableStateOf<SourceConfigDto?>(null) }
    var deletingSource by remember { mutableStateOf<SourceConfigDto?>(null) }

    var editingTarget by remember { mutableStateOf<TargetConfigDto?>(null) }
    var addingTarget by remember { mutableStateOf(false) }
    var pickingDirForTarget by remember { mutableStateOf<TargetConfigDto?>(null) }
    var deletingTarget by remember { mutableStateOf<TargetConfigDto?>(null) }

    Scaffold(
        containerColor = ReelBackground,
        topBar = {
            TopAppBar(
                colors = TopAppBarDefaults.topAppBarColors(containerColor = ReelSurface),
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                title = { Text("设置", fontWeight = FontWeight.SemiBold) },
                actions = {
                    IconButton(onClick = onReloadSettings, enabled = !state.settingsLoading) {
                        Icon(Icons.Filled.Refresh, contentDescription = "刷新设置")
                    }
                },
            )
        },
    ) { innerPadding ->
        Box(
            modifier =
                Modifier
                    .fillMaxSize()
                    .padding(innerPadding),
        ) {
            Column(
                modifier =
                    Modifier
                        .fillMaxSize()
                        .verticalScroll(rememberScrollState())
                        .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                // 1) Source paths management (prominent & first for quick mobile edits)
                SettingsSectionCard(
                    title = "源路径 (${bundle?.sources?.size ?: 0})",
                    action = {
                        Button(
                            onClick = { addingSource = true },
                            enabled = bundle != null && !state.settingsSaving,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(3.dp))
                            Text("添加源")
                        }
                    },
                ) {
                    if (state.settingsLoading && bundle == null) {
                        Box(modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(modifier = Modifier.size(24.dp))
                        }
                    } else if (bundle != null) {
                        if (bundle.sources.isEmpty()) {
                            Text("还没有源路径，点击右上角「+ 添加源」选择视频文件夹。", color = ReelMuted, style = MaterialTheme.typography.bodySmall)
                        }
                        bundle.sources.forEach { src ->
                            val check = state.pathChecks["source:${src.id}"]
                            val host = hostPaths["source:${src.id}"]?.host.orEmpty()
                            SourceConfigCard(
                                source = src,
                                hostPath = host,
                                check = check,
                                busy = state.settingsSaving,
                                onToggleEnabled = { onToggleSourceEnabled(src.id, it) },
                                onPickDir = { pickingDirForSource = src },
                                onEdit = { editingSource = src },
                                onDelete = { deletingSource = src },
                            )
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            OutlinedButton(
                                onClick = onTestAllPaths,
                                modifier = Modifier.weight(1f),
                            ) {
                                Text("检测路径")
                            }
                            Button(
                                onClick = onTriggerScanAll,
                                modifier = Modifier.weight(1.2f),
                            ) {
                                Text("扫描全部源")
                            }
                        }
                    }
                }

                // 2) Organize target paths management
                SettingsSectionCard(
                    title = "整理目标路径 (${bundle?.targets?.size ?: 0})",
                    action = {
                        Button(
                            onClick = { addingTarget = true },
                            enabled = bundle != null && !state.settingsSaving,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(3.dp))
                            Text("添加目标")
                        }
                    },
                ) {
                    if (bundle != null) {
                        if (bundle.targets.isEmpty()) {
                            Text("还没有整理目标，点击右上角「+ 添加目标」配置归档目录。", color = ReelMuted, style = MaterialTheme.typography.bodySmall)
                        }
                        bundle.targets.forEach { tgt ->
                            val check = state.pathChecks["target:${tgt.id}"]
                            val host = hostPaths["target:${tgt.id}"]?.host.orEmpty()
                            TargetConfigCard(
                                target = tgt,
                                hostPath = host,
                                check = check,
                                busy = state.settingsSaving,
                                onPickDir = { pickingDirForTarget = tgt },
                                onEdit = { editingTarget = tgt },
                                onDelete = { deletingTarget = tgt },
                            )
                        }
                    }
                }

                // 3) Connection & Client preferences
                SettingsSectionCard(title = "连接与客户端") {
                    InfoLine(label = "服务器", value = state.serverUrl)
                    InfoLine(label = "当前账号", value = state.username)
                    InfoLine(
                        label = "客户端版本",
                        value = "v${BuildConfig.VERSION_NAME} (build ${BuildConfig.VERSION_CODE})",
                    )
                    if (state.updateDownloading) {
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                text = "正在下载新版本 ${(state.updateProgress * 100).roundToInt()}%…",
                                style = MaterialTheme.typography.bodySmall,
                                color = ReelAccent,
                            )
                            LinearProgressIndicator(
                                progress = { state.updateProgress.coerceIn(0f, 1f) },
                                modifier = Modifier.fillMaxWidth(),
                                color = ReelAccent,
                            )
                        }
                    } else {
                        val upd = state.availableUpdate
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            OutlinedButton(
                                onClick = onCheckUpdate,
                                enabled = !state.updateChecking,
                                modifier = Modifier.weight(1f),
                            ) {
                                Text(if (state.updateChecking) "检查中…" else "检查更新")
                            }
                            if (upd != null) {
                                Button(
                                    onClick = onDownloadInstallUpdate,
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Text(
                                        if (state.downloadedApkPath != null) {
                                            "立即安装 v${upd.versionName}"
                                        } else {
                                            "更新 v${upd.versionName}"
                                        },
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                    }
                    if (state.updateError.isNotBlank()) {
                        Text(state.updateError, color = ReelDanger, style = MaterialTheme.typography.bodySmall)
                    }
                    HorizontalDivider(color = ReelSurfaceVariant)
                    SwitchRow(
                        title = "打分后自动切下一条",
                        subtitle = "播放界面评 1~5 星后自动上滑到下一个视频",
                        checked = state.autoAdvanceOnRate,
                        onCheckedChange = { onToggleAutoAdvance() },
                    )
                    SwitchRow(
                        title = "单视频循环播放",
                        subtitle = "播完当前视频后自动从头重播",
                        checked = state.loopEnabled,
                        onCheckedChange = { onToggleLoop() },
                    )
                    HorizontalDivider(color = ReelSurfaceVariant)
                    SwitchRow(
                        title = "实时转码（HLS）",
                        subtitle = "开启后走服务端核显实时转码，关闭则原画直连",
                        checked = state.transcodeEnabled,
                        onCheckedChange = onToggleTranscode,
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = "默认播放清晰度",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            listOf("orig" to "原画", "1080p" to "1080p", "720p" to "720p").forEach { (key, label) ->
                                val selected = state.streamQuality == key
                                if (selected) {
                                    Button(
                                        onClick = { onSetQuality(key) },
                                        modifier = Modifier.weight(1f),
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                    ) {
                                        Text(label, maxLines = 1)
                                    }
                                } else {
                                    OutlinedButton(
                                        onClick = { onSetQuality(key) },
                                        modifier = Modifier.weight(1f),
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                    ) {
                                        Text(label, maxLines = 1)
                                    }
                                }
                            }
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        OutlinedButton(
                            onClick = onRefreshToken,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text("续期登录")
                        }
                        OutlinedButton(
                            onClick = onLogout,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text("退出登录", color = ReelDanger)
                        }
                    }
                }

                // 4) Server playback & organize settings
                SettingsSectionCard(title = "服务端播放与整理设置") {
                    if (state.settingsError.isNotBlank()) {
                        Text(state.settingsError, color = ReelDanger, style = MaterialTheme.typography.bodySmall)
                    } else if (bundle != null) {
                        if (bundle.targets.isNotEmpty()) {
                            Text("默认整理目标", style = MaterialTheme.typography.labelMedium, color = ReelMuted)
                            bundle.targets.forEach { tgt ->
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    RadioButton(
                                        selected = defaultTarget == tgt.id,
                                        onClick = { defaultTarget = tgt.id },
                                    )
                                    Text("${tgt.name} (${tgt.id})")
                                }
                            }
                            HorizontalDivider(color = ReelSurfaceVariant)
                        }

                        SwitchRow(
                            title = "整理前要求已观看",
                            subtitle = "整理中心默认只筛选已看视频",
                            checked = requireWatched,
                            onCheckedChange = { requireWatched = it },
                        )
                        SwitchRow(
                            title = "复制整理后保留在列表",
                            subtitle = "copy 模式整理后仍在列表中显示并打标签",
                            checked = keepInList,
                            onCheckedChange = { keepInList = it },
                        )
                        SwitchRow(
                            title = "整理中心执行前确认",
                            subtitle = "整理中心点击整理时弹出确认提示",
                            checked = confirmOrganize,
                            onCheckedChange = { confirmOrganize = it },
                        )
                        HorizontalDivider(color = ReelSurfaceVariant)
                        SwitchRow(
                            title = "保存播放续播进度",
                            subtitle = "切走视频时记录当前播放秒数",
                            checked = saveProgress,
                            onCheckedChange = { saveProgress = it },
                        )
                        SwitchRow(
                            title = "标为未看时重置进度",
                            subtitle = "手动取消已看后从头播放",
                            checked = resetOnUnwatch,
                            onCheckedChange = { resetOnUnwatch = it },
                        )
                        Column(modifier = Modifier.fillMaxWidth()) {
                            val pct = (watchedThreshold * 100.0).roundToInt()
                            Text(
                                text = "自动标记已看阈值：$pct%",
                                style = MaterialTheme.typography.bodyMedium,
                            )
                            Slider(
                                value = watchedThreshold.toFloat().coerceIn(0f, 1f),
                                onValueChange = { watchedThreshold = ((it * 20).roundToInt() / 20.0) },
                                valueRange = 0f..1f,
                            )
                        }

                        Button(
                            onClick = {
                                onSaveServerSettings(
                                    bundle.organize.copy(
                                        defaultTarget = defaultTarget,
                                        requireWatched = requireWatched,
                                        keepOrganizedInList = keepInList,
                                        confirmOrganize = confirmOrganize,
                                    ),
                                    bundle.playback.copy(
                                        watchedThreshold = watchedThreshold,
                                        saveProgress = saveProgress,
                                        resetProgressOnUnwatch = resetOnUnwatch,
                                    ),
                                )
                            },
                            enabled = !state.settingsSaving,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            if (state.settingsSaving) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.onPrimary,
                                )
                            } else {
                                Text("保存服务端设置")
                            }
                        }
                    }
                }

                Spacer(Modifier.height(24.dp))
            }

            if (state.toastMessage != null) {
                Surface(
                    color = Color.Black.copy(alpha = 0.85f),
                    shape = RoundedCornerShape(20.dp),
                    modifier =
                        Modifier
                            .align(Alignment.BottomCenter)
                            .padding(bottom = 18.dp),
                ) {
                    Text(
                        text = state.toastMessage,
                        color = Color.White,
                        style = MaterialTheme.typography.bodyMedium,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 9.dp),
                    )
                }
            }
        }
    }

    // Source dialogs
    if (addingSource || editingSource != null) {
        EditSourceDialog(
            initial = editingSource,
            existingIds =
                bundle
                    ?.sources
                    ?.map { it.id }
                    ?.toSet()
                    .orEmpty(),
            onBrowseDirs = onBrowseDirs,
            onMkdirDir = onMkdirDir,
            onSave = { origId, updated ->
                addingSource = false
                editingSource = null
                onSaveSource(origId, updated)
            },
            onDismiss = {
                addingSource = false
                editingSource = null
            },
        )
    }

    pickingDirForSource?.let { src ->
        DirectoryPickerDialog(
            title = "选择「${src.name}」目录",
            initialPath = src.path,
            onBrowse = onBrowseDirs,
            onMkdir = onMkdirDir,
            onChoose = { newPath ->
                pickingDirForSource = null
                onSaveSource(src.id, src.copy(path = newPath))
            },
            onDismiss = { pickingDirForSource = null },
        )
    }

    deletingSource?.let { src ->
        AlertDialog(
            onDismissRequest = { deletingSource = null },
            title = { Text("移除源路径？") },
            text = { Text("确定要从配置中移除「${src.name}」（${src.path}）吗？不会删除磁盘上的视频文件。") },
            confirmButton = {
                TextButton(
                    onClick = {
                        deletingSource = null
                        onDeleteSource(src.id)
                    },
                ) {
                    Text("移除", color = ReelDanger)
                }
            },
            dismissButton = {
                TextButton(onClick = { deletingSource = null }) { Text("取消") }
            },
        )
    }

    // Target dialogs
    if (addingTarget || editingTarget != null) {
        EditTargetDialog(
            initial = editingTarget,
            existingIds =
                bundle
                    ?.targets
                    ?.map { it.id }
                    ?.toSet()
                    .orEmpty(),
            onBrowseDirs = onBrowseDirs,
            onMkdirDir = onMkdirDir,
            onSave = { origId, updated ->
                addingTarget = false
                editingTarget = null
                onSaveTarget(origId, updated)
            },
            onDismiss = {
                addingTarget = false
                editingTarget = null
            },
        )
    }

    pickingDirForTarget?.let { tgt ->
        DirectoryPickerDialog(
            title = "选择「${tgt.name}」目标目录",
            initialPath = tgt.path,
            onBrowse = onBrowseDirs,
            onMkdir = onMkdirDir,
            onChoose = { newPath ->
                pickingDirForTarget = null
                onSaveTarget(tgt.id, tgt.copy(path = newPath))
            },
            onDismiss = { pickingDirForTarget = null },
        )
    }

    deletingTarget?.let { tgt ->
        AlertDialog(
            onDismissRequest = { deletingTarget = null },
            title = { Text("移除整理目标？") },
            text = { Text("确定要从配置中移除整理目标「${tgt.name}」（${tgt.path}）吗？不会删除磁盘文件。") },
            confirmButton = {
                TextButton(
                    onClick = {
                        deletingTarget = null
                        onDeleteTarget(tgt.id)
                    },
                ) {
                    Text("移除", color = ReelDanger)
                }
            },
            dismissButton = {
                TextButton(onClick = { deletingTarget = null }) { Text("取消") }
            },
        )
    }
}

@Composable
private fun SourceConfigCard(
    source: SourceConfigDto,
    hostPath: String,
    check: PathTestResult?,
    busy: Boolean,
    onToggleEnabled: (Boolean) -> Unit,
    onPickDir: () -> Unit,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
) {
    Surface(
        color = ReelSurfaceVariant,
        shape = RoundedCornerShape(12.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = source.name.ifBlank { source.id },
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    PathStatusPill(check = check, okLabel = "✓ 可读")
                }
                Switch(
                    checked = source.enabled,
                    enabled = !busy,
                    onCheckedChange = onToggleEnabled,
                )
            }

            Text(
                text = source.path,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
            if (hostPath.isNotBlank()) {
                Text(
                    text = "宿主机：$hostPath",
                    style = MaterialTheme.typography.labelSmall,
                    color = ReelMuted,
                )
            }
            if (check != null && !check.ok && check.message.isNotBlank()) {
                Text(
                    text = "⚠ ${check.message}",
                    style = MaterialTheme.typography.labelSmall,
                    color = ReelDanger,
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedButton(
                    onClick = onPickDir,
                    enabled = !busy,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.weight(1.2f),
                ) {
                    Icon(Icons.Filled.FolderOpen, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("选目录", maxLines = 1)
                }
                OutlinedButton(
                    onClick = onEdit,
                    enabled = !busy,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("编辑", maxLines = 1)
                }
                IconButton(onClick = onDelete, enabled = !busy, modifier = Modifier.size(36.dp)) {
                    Icon(Icons.Filled.DeleteOutline, contentDescription = "移除", tint = ReelDanger)
                }
            }
        }
    }
}

@Composable
private fun TargetConfigCard(
    target: TargetConfigDto,
    hostPath: String,
    check: PathTestResult?,
    busy: Boolean,
    onPickDir: () -> Unit,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
) {
    Surface(
        color = ReelSurfaceVariant,
        shape = RoundedCornerShape(12.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = target.name.ifBlank { target.id },
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Surface(
                    color = ReelAccent.copy(alpha = 0.18f),
                    shape = RoundedCornerShape(999.dp),
                ) {
                    Text(
                        text = if (target.mode == "copy") "复制" else "移动",
                        color = ReelAccent,
                        style = MaterialTheme.typography.labelSmall,
                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                    )
                }
                PathStatusPill(check = check, okLabel = "✓ 可写")
            }

            Text(
                text = target.path,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
            if (hostPath.isNotBlank()) {
                Text(
                    text = "宿主机：$hostPath",
                    style = MaterialTheme.typography.labelSmall,
                    color = ReelMuted,
                )
            }
            val subLabel = target.subdirTemplate.ifBlank { "平铺根目录" }
            Text(
                text = "子目录：$subLabel · 模板：${target.template}",
                style = MaterialTheme.typography.labelSmall,
                color = ReelMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (check != null && !check.ok && check.message.isNotBlank()) {
                Text(
                    text = "⚠ ${check.message}",
                    style = MaterialTheme.typography.labelSmall,
                    color = ReelDanger,
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedButton(
                    onClick = onPickDir,
                    enabled = !busy,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.weight(1.2f),
                ) {
                    Icon(Icons.Filled.FolderOpen, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("选目录", maxLines = 1)
                }
                OutlinedButton(
                    onClick = onEdit,
                    enabled = !busy,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("编辑", maxLines = 1)
                }
                IconButton(onClick = onDelete, enabled = !busy, modifier = Modifier.size(36.dp)) {
                    Icon(Icons.Filled.DeleteOutline, contentDescription = "移除", tint = ReelDanger)
                }
            }
        }
    }
}

@Composable
private fun PathStatusPill(
    check: PathTestResult?,
    okLabel: String,
) {
    if (check == null) return
    val bg = if (check.ok) ReelWatched.copy(alpha = 0.16f) else ReelDanger.copy(alpha = 0.18f)
    val fg = if (check.ok) ReelWatched else ReelDanger
    Surface(color = bg, shape = RoundedCornerShape(999.dp)) {
        Text(
            text = if (check.ok) okLabel else "✗ 异常",
            color = fg,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
        )
    }
}

@Composable
private fun SettingsSectionCard(
    title: String,
    action: (@Composable () -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    Card(
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = ReelSurface),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                action?.invoke()
            }
            content()
        }
    }
}

@Composable
private fun InfoLine(
    label: String,
    value: String,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, style = MaterialTheme.typography.bodyMedium, color = ReelMuted)
        Text(
            text = value,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun SwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Text(subtitle, style = MaterialTheme.typography.labelSmall, color = ReelMuted)
        }
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}
