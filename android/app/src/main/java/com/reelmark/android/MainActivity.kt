package com.reelmark.android

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import com.reelmark.android.ui.AppScreen
import com.reelmark.android.ui.BrowseScreen
import com.reelmark.android.ui.LoginScreen
import com.reelmark.android.ui.PlayerScreen
import com.reelmark.android.ui.ReelmarkViewModel
import com.reelmark.android.ui.SettingsScreen
import com.reelmark.android.ui.theme.ReelAccent
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelmarkTheme
import kotlin.math.roundToInt

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            ReelmarkTheme {
                val vm: ReelmarkViewModel = viewModel()
                val state by vm.uiState.collectAsState()

                when (state.screen) {
                    AppScreen.LOGIN -> {
                        LoginScreen(
                            state = state,
                            onServerUrlChange = vm::updateServerUrl,
                            onUsernameChange = vm::updateUsername,
                            onPasswordChange = vm::updatePassword,
                            onTestConnection = vm::testConnection,
                            onLogin = vm::login,
                        )
                    }

                    AppScreen.BROWSE -> {
                        BrowseScreen(
                            state = state,
                            onSelectSource = vm::selectSource,
                            onEnterDir = vm::enterDirectory,
                            onBreadcrumbClick = vm::navigateToBreadcrumb,
                            onNavigateUp = vm::navigateUpDirectory,
                            onFilterChange = vm::setFilter,
                            onSortChange = vm::setSort,
                            onSearchQueryChange = vm::setSearchQuery,
                            onSubmitSearch = vm::submitSearch,
                            onLoadMore = vm::loadMoreBrowse,
                            onRefresh = vm::refreshBrowse,
                            onToggleSelect = vm::toggleSelect,
                            onSelectAllVisible = vm::selectAllVisible,
                            onClearSelection = vm::clearSelection,
                            onBatchMarkWatched = vm::batchMarkWatched,
                            onBatchRate = vm::batchRateSelected,
                            onBatchOrganize = vm::batchOrganizeSelected,
                            onClearToast = vm::clearToast,
                            onOpenSettings = vm::openSettings,
                            onOpenPlayer = vm::openPlayer,
                            onLogout = vm::logout,
                        )
                    }

                    AppScreen.SETTINGS -> {
                        SettingsScreen(
                            state = state,
                            onBack = vm::closeSettings,
                            onReloadSettings = vm::loadSettings,
                            onTestAllPaths = vm::testAllPaths,
                            onToggleAutoAdvance = vm::toggleAutoAdvanceOnRate,
                            onToggleLoop = vm::toggleLoop,
                            onToggleTranscode = vm::setTranscodeEnabled,
                            onSetQuality = vm::setStreamQuality,
                            onRefreshToken = vm::refreshToken,
                            onTriggerScanAll = vm::triggerScanAll,
                            onSaveSource = vm::saveSource,
                            onToggleSourceEnabled = vm::toggleSourceEnabled,
                            onDeleteSource = vm::deleteSource,
                            onSaveTarget = vm::saveTarget,
                            onDeleteTarget = vm::deleteTarget,
                            onBrowseDirs = vm::browseContainerDirs,
                            onMkdirDir = vm::mkdirContainerDir,
                            onSaveServerSettings = vm::saveServerSettings,
                            onCheckUpdate = { vm.checkForUpdate(silent = false) },
                            onDownloadInstallUpdate = vm::downloadAndInstallUpdate,
                            onLogout = vm::logout,
                            onClearToast = vm::clearToast,
                        )
                    }

                    AppScreen.PLAYER -> {
                        PlayerScreen(
                            state = state,
                            okHttpClient = vm.okHttpClient,
                            streamUrlFor = vm::streamUrl,
                            onPageChanged = vm::onPlayerPageChanged,
                            onRate = vm::rateMedia,
                            onToggleWatched = vm::toggleWatched,
                            onDelete = vm::deleteMedia,
                            onOrganize = vm::organizeSingleMedia,
                            onUpdateOrgMeta = vm::updateOrgMeta,
                            onReportProgress = vm::reportProgress,
                            onReportDuration = vm::reportDuration,
                            onToggleAutoAdvance = vm::toggleAutoAdvanceOnRate,
                            onCycleSpeed = vm::cyclePlaybackSpeed,
                            onToggleTranscode = vm::setTranscodeEnabled,
                            onSetQuality = vm::setStreamQuality,
                            onStopHls = vm::stopHlsSession,
                            onToggleLoop = vm::toggleLoop,
                            onClearToast = vm::clearToast,
                            onBack = vm::closePlayer,
                        )
                    }
                }

                val upd = state.availableUpdate
                if (state.showUpdateDialog && upd != null) {
                    AlertDialog(
                        onDismissRequest = vm::dismissUpdateDialog,
                        title = { Text("发现新版本 v${upd.versionName}") },
                        text = {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (upd.notes.isNotBlank()) {
                                    Text(upd.notes, style = MaterialTheme.typography.bodyMedium)
                                }
                                if (state.updateDownloading) {
                                    Text(
                                        text = "正在下载安装包 ${(state.updateProgress * 100).roundToInt()}%…",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = ReelAccent,
                                    )
                                    LinearProgressIndicator(
                                        progress = { state.updateProgress.coerceIn(0f, 1f) },
                                        modifier = Modifier.fillMaxWidth(),
                                        color = ReelAccent,
                                    )
                                }
                                if (state.updateError.isNotBlank()) {
                                    Text(
                                        text = state.updateError,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = ReelDanger,
                                    )
                                }
                            }
                        },
                        confirmButton = {
                            TextButton(
                                onClick = vm::downloadAndInstallUpdate,
                                enabled = !state.updateDownloading,
                            ) {
                                Text(
                                    when {
                                        state.updateDownloading -> "下载中…"
                                        state.downloadedApkPath != null -> "立即安装"
                                        else -> "下载并安装"
                                    },
                                )
                            }
                        },
                        dismissButton = {
                            if (!state.updateDownloading) {
                                TextButton(onClick = vm::dismissUpdateDialog) {
                                    Text("稍后再说")
                                }
                            }
                        },
                    )
                }
            }
        }
    }
}
