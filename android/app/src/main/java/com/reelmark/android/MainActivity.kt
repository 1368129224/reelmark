package com.reelmark.android

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.lifecycle.viewmodel.compose.viewModel
import com.reelmark.android.ui.AppScreen
import com.reelmark.android.ui.BrowseScreen
import com.reelmark.android.ui.LoginScreen
import com.reelmark.android.ui.PlayerScreen
import com.reelmark.android.ui.ReelmarkViewModel
import com.reelmark.android.ui.SettingsScreen
import com.reelmark.android.ui.theme.ReelmarkTheme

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
                            onUpdateOrgMeta = vm::updateOrgMeta,
                            onReportProgress = vm::reportProgress,
                            onReportDuration = vm::reportDuration,
                            onToggleAutoAdvance = vm::toggleAutoAdvanceOnRate,
                            onCycleSpeed = vm::cyclePlaybackSpeed,
                            onCycleQuality = vm::cycleStreamQuality,
                            onSetQuality = vm::setStreamQuality,
                            onStopHls = vm::stopHlsSession,
                            onToggleLoop = vm::toggleLoop,
                            onClearToast = vm::clearToast,
                            onBack = vm::closePlayer,
                        )
                    }
                }
            }
        }
    }
}
