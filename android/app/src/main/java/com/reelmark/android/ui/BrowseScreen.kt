package com.reelmark.android.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.DriveFileMove
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.reelmark.android.data.model.MediaItem
import com.reelmark.android.data.model.TargetInfo
import com.reelmark.android.ui.theme.ReelAccent
import com.reelmark.android.ui.theme.ReelBackground
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelMuted
import com.reelmark.android.ui.theme.ReelStar
import com.reelmark.android.ui.theme.ReelSurface
import com.reelmark.android.ui.theme.ReelSurfaceVariant
import com.reelmark.android.ui.theme.ReelWatched
import kotlinx.coroutines.delay
import java.util.Locale

private val FILTER_OPTIONS =
    listOf(
        "" to "全部",
        "unwatched" to "未看",
        "watching" to "在看",
        "watched" to "已看",
        "unrated" to "未评",
        "rated" to "已评",
        "organized" to "已整理",
    )

private val SORT_OPTIONS =
    listOf(
        Triple("name", "asc", "名称 ↑"),
        Triple("name", "desc", "名称 ↓"),
        Triple("mtime", "desc", "最新 ↓"),
        Triple("rating", "desc", "评分 ↓"),
        Triple("size", "desc", "大小 ↓"),
        Triple("duration", "desc", "时长 ↓"),
    )

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BrowseScreen(
    state: ReelmarkUiState,
    onSelectSource: (String) -> Unit,
    onEnterDir: (String) -> Unit,
    onBreadcrumbClick: (Int) -> Unit,
    onNavigateUp: () -> Boolean,
    onFilterChange: (String) -> Unit,
    onSortChange: (String, String) -> Unit,
    onSearchQueryChange: (String) -> Unit,
    onSubmitSearch: () -> Unit,
    onLoadMore: () -> Unit,
    onRefresh: () -> Unit,
    onToggleSelect: (Long) -> Unit,
    onSelectAllVisible: () -> Unit,
    onClearSelection: () -> Unit,
    onBatchMarkWatched: (Boolean) -> Unit,
    onBatchRate: (Int) -> Unit,
    onBatchOrganize: (String) -> Unit,
    onClearToast: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenPlayer: (Int) -> Unit,
    onLogout: () -> Unit,
) {
    var sourceMenuOpen by remember { mutableStateOf(false) }
    var sortMenuOpen by remember { mutableStateOf(false) }
    var searchExpanded by remember { mutableStateOf(state.searchQuery.isNotBlank()) }
    var logoutConfirmOpen by remember { mutableStateOf(false) }
    var organizeDialogOpen by remember { mutableStateOf(false) }
    var batchRateDialogOpen by remember { mutableStateOf(false) }
    val listState = rememberLazyListState()

    LaunchedEffect(state.selectedSourceId, state.currentDir, state.filter) {
        listState.scrollToItem(0)
    }

    val hasSelection = state.selectedIds.isNotEmpty()

    BackHandler(enabled = hasSelection || state.currentDir.isNotBlank()) {
        if (hasSelection) {
            onClearSelection()
        } else {
            onNavigateUp()
        }
    }

    LaunchedEffect(state.toastMessage) {
        if (state.toastMessage != null) {
            delay(2200L)
            onClearToast()
        }
    }

    val selectedSource = state.sources.firstOrNull { it.id == state.selectedSourceId }

    Scaffold(
        containerColor = ReelBackground,
        topBar = {
            TopAppBar(
                colors = TopAppBarDefaults.topAppBarColors(containerColor = ReelSurface),
                navigationIcon = {
                    IconButton(onClick = onOpenSettings) {
                        Icon(Icons.Filled.Settings, contentDescription = "设置")
                    }
                },
                title = {
                    Box {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.clickable { sourceMenuOpen = true },
                        ) {
                            Text(
                                text = selectedSource?.let { "${it.name} (${it.total})" } ?: "Reelmark",
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Icon(Icons.Filled.ArrowDropDown, contentDescription = "切换源")
                        }
                        DropdownMenu(
                            expanded = sourceMenuOpen,
                            onDismissRequest = { sourceMenuOpen = false },
                        ) {
                            state.sources.forEach { src ->
                                DropdownMenuItem(
                                    text = { Text("${src.name} (${src.total})") },
                                    onClick = {
                                        sourceMenuOpen = false
                                        onSelectSource(src.id)
                                    },
                                )
                            }
                        }
                    }
                },
                actions = {
                    IconButton(onClick = { searchExpanded = !searchExpanded }) {
                        Icon(Icons.Filled.Search, contentDescription = "搜索")
                    }
                    Box {
                        IconButton(onClick = { sortMenuOpen = true }) {
                            Icon(Icons.AutoMirrored.Filled.Sort, contentDescription = "排序")
                        }
                        DropdownMenu(
                            expanded = sortMenuOpen,
                            onDismissRequest = { sortMenuOpen = false },
                        ) {
                            SORT_OPTIONS.forEach { (field, ord, label) ->
                                val selected = state.sortField == field && state.sortOrder == ord
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = label,
                                            color = if (selected) ReelAccent else Color.Unspecified,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                        )
                                    },
                                    onClick = {
                                        sortMenuOpen = false
                                        onSortChange(field, ord)
                                    },
                                )
                            }
                        }
                    }
                    IconButton(onClick = onRefresh) {
                        Icon(Icons.Filled.Refresh, contentDescription = "刷新")
                    }
                    IconButton(onClick = { logoutConfirmOpen = true }) {
                        Icon(Icons.AutoMirrored.Filled.Logout, contentDescription = "退出登录")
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
            Column(modifier = Modifier.fillMaxSize()) {
                // Source switcher strip + Filter & Breadcrumb bar
                Column(
                    modifier =
                        Modifier
                            .fillMaxWidth()
                            .background(ReelSurface)
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (state.sources.size > 1) {
                        Row(
                            modifier =
                                Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            state.sources.forEach { src ->
                                val active = src.id == state.selectedSourceId
                                Surface(
                                    shape = RoundedCornerShape(999.dp),
                                    color = if (active) ReelAccent else ReelSurfaceVariant,
                                    modifier =
                                        Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .clickable { onSelectSource(src.id) },
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                                    ) {
                                        Icon(
                                            imageVector = Icons.Filled.Folder,
                                            contentDescription = null,
                                            tint = if (active) Color.White else ReelStar,
                                            modifier = Modifier.size(15.dp),
                                        )
                                        Text(
                                            text = "${src.name} (${src.total})",
                                            color = if (active) Color.White else MaterialTheme.colorScheme.onSurface,
                                            style = MaterialTheme.typography.labelLarge,
                                            fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                        )
                                    }
                                }
                            }
                        }
                    }

                    if (searchExpanded) {
                        OutlinedTextField(
                            value = state.searchQuery,
                            onValueChange = onSearchQueryChange,
                            placeholder = { Text("搜索文件名、标题或分类…") },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { onSubmitSearch() }),
                            trailingIcon = {
                                Row {
                                    if (state.searchQuery.isNotBlank()) {
                                        IconButton(
                                            onClick = {
                                                onSearchQueryChange("")
                                                onSubmitSearch()
                                            },
                                        ) {
                                            Icon(Icons.Filled.Close, contentDescription = "清空")
                                        }
                                    }
                                    IconButton(onClick = onSubmitSearch) {
                                        Icon(Icons.Filled.Search, contentDescription = "执行搜索")
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }

                    Row(
                        modifier =
                            Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FILTER_OPTIONS.forEach { (key, label) ->
                            FilterChip(
                                selected = state.filter == key,
                                onClick = { onFilterChange(key) },
                                label = { Text(label) },
                            )
                        }
                    }

                    // Breadcrumb + quick start swipe player button
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Row(
                            modifier =
                                Modifier
                                    .weight(1f)
                                    .horizontalScroll(rememberScrollState()),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            TextButton(
                                onClick = { onBreadcrumbClick(-1) },
                                contentPadding = PaddingValues(horizontal = 6.dp, vertical = 0.dp),
                            ) {
                                Text(selectedSource?.name ?: "源根目录")
                            }
                            state.breadcrumb.forEachIndexed { idx, crumbPath ->
                                Text("/", color = ReelMuted)
                                TextButton(
                                    onClick = { onBreadcrumbClick(idx) },
                                    contentPadding = PaddingValues(horizontal = 6.dp, vertical = 0.dp),
                                ) {
                                    Text(crumbPath.substringAfterLast('/'))
                                }
                            }
                        }

                        if (state.items.isNotEmpty()) {
                            Button(
                                onClick = { onOpenPlayer(0) },
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                            ) {
                                Icon(Icons.Filled.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("刷片 (${state.items.size})")
                            }
                        }
                    }

                    if (state.items.isNotEmpty()) {
                        val watchedCount = state.items.count { it.watched }
                        val ratedCount = state.items.count { it.rating > 0 }
                        Text(
                            text = "本页 ${state.items.size} 个视频 · 已看 $watchedCount · 已评 $ratedCount",
                            style = MaterialTheme.typography.labelSmall,
                            color = ReelMuted,
                        )
                    }

                    // Multi-select batch action bar (shown when at least one item is checked)
                    if (hasSelection) {
                        Surface(
                            color = ReelSurfaceVariant,
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Text(
                                        text = "已选 ${state.selectedIds.size} 项",
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.SemiBold,
                                    )
                                    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                        val allSelected = state.items.isNotEmpty() && state.selectedIds.size == state.items.size
                                        TextButton(
                                            onClick = onSelectAllVisible,
                                            enabled = !state.batchBusy,
                                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                                        ) {
                                            Text(if (allSelected) "取消全选" else "全选本页")
                                        }
                                        TextButton(
                                            onClick = onClearSelection,
                                            enabled = !state.batchBusy,
                                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                                        ) {
                                            Text("清空")
                                        }
                                    }
                                }
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    OutlinedButton(
                                        onClick = { onBatchMarkWatched(true) },
                                        enabled = !state.batchBusy,
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text("已看", maxLines = 1)
                                    }
                                    OutlinedButton(
                                        onClick = { onBatchMarkWatched(false) },
                                        enabled = !state.batchBusy,
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text("未看", maxLines = 1)
                                    }
                                    OutlinedButton(
                                        onClick = { batchRateDialogOpen = true },
                                        enabled = !state.batchBusy,
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text("打分", maxLines = 1)
                                    }
                                    Button(
                                        onClick = { organizeDialogOpen = true },
                                        enabled = !state.batchBusy && state.targets.isNotEmpty(),
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp),
                                        modifier = Modifier.weight(1.3f),
                                    ) {
                                        if (state.batchBusy) {
                                            CircularProgressIndicator(
                                                modifier = Modifier.size(16.dp),
                                                strokeWidth = 2.dp,
                                                color = MaterialTheme.colorScheme.onPrimary,
                                            )
                                        } else {
                                            Icon(
                                                Icons.AutoMirrored.Filled.DriveFileMove,
                                                contentDescription = null,
                                                modifier = Modifier.size(16.dp),
                                            )
                                            Spacer(Modifier.width(4.dp))
                                            Text("整理", maxLines = 1)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                if (state.browseError.isNotBlank()) {
                    Text(
                        text = state.browseError,
                        color = ReelDanger,
                        modifier = Modifier.padding(14.dp),
                    )
                }

                if (state.browseLoading) {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator()
                    }
                } else if (state.dirs.isEmpty() && state.items.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text("当前目录没有可播放的视频", color = ReelMuted)
                    }
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        itemsIndexed(state.dirs) { _, dirPath ->
                            DirectoryRow(
                                name = dirPath.substringAfterLast('/'),
                                onClick = { onEnterDir(dirPath) },
                            )
                        }
                        itemsIndexed(state.items, key = { _, it -> it.id }) { idx, item ->
                            val checked = item.id in state.selectedIds
                            MediaItemRow(
                                item = item,
                                checked = checked,
                                selectionMode = hasSelection,
                                onToggleCheck = { onToggleSelect(item.id) },
                                onPlay = { onOpenPlayer(idx) },
                            )
                        }
                        if (state.items.size < state.totalItems) {
                            item(key = "load_more") {
                                OutlinedButton(
                                    onClick = onLoadMore,
                                    enabled = !state.loadingMore,
                                    modifier = Modifier.fillMaxWidth().padding(vertical = 6.dp),
                                ) {
                                    if (state.loadingMore) {
                                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                                        Spacer(Modifier.width(8.dp))
                                        Text("加载中…")
                                    } else {
                                        Text("加载更多（已显示 ${state.items.size} / ${state.totalItems}）")
                                    }
                                }
                            }
                        }
                    }
                }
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

    if (organizeDialogOpen) {
        BatchOrganizeDialog(
            count = state.selectedIds.size,
            targets = state.targets,
            defaultTargetId = state.capabilities.defaultTarget,
            onDismiss = { organizeDialogOpen = false },
            onConfirm = { targetId ->
                organizeDialogOpen = false
                onBatchOrganize(targetId)
            },
        )
    }

    if (logoutConfirmOpen) {
        AlertDialog(
            onDismissRequest = { logoutConfirmOpen = false },
            title = { Text("确认退出登录") },
            text = { Text("退出后需要重新输入密码连接服务器，确定退出吗？") },
            confirmButton = {
                TextButton(
                    onClick = {
                        logoutConfirmOpen = false
                        onLogout()
                    },
                ) {
                    Text("退出登录", color = ReelDanger)
                }
            },
            dismissButton = {
                TextButton(onClick = { logoutConfirmOpen = false }) {
                    Text("取消")
                }
            },
        )
    }

    if (batchRateDialogOpen) {
        BatchRateDialog(
            count = state.selectedIds.size,
            onDismiss = { batchRateDialogOpen = false },
            onPickStars = { stars ->
                batchRateDialogOpen = false
                onBatchRate(stars)
            },
        )
    }
}

@Composable
private fun BatchRateDialog(
    count: Int,
    onDismiss: () -> Unit,
    onPickStars: (Int) -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("批量打分（$count 个视频）") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("选择星级后会同步将所选视频标为已看：", color = ReelMuted, style = MaterialTheme.typography.bodySmall)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceEvenly,
                ) {
                    for (star in 1..5) {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            modifier =
                                Modifier
                                    .clip(RoundedCornerShape(10.dp))
                                    .clickable { onPickStars(star) }
                                    .padding(horizontal = 8.dp, vertical = 6.dp),
                        ) {
                            Icon(Icons.Filled.Star, contentDescription = "${star}星", tint = ReelStar, modifier = Modifier.size(30.dp))
                            Text("$star", color = ReelStar, fontWeight = FontWeight.Bold)
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { onPickStars(0) }) {
                Text("清除评分")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}

@Composable
private fun BatchOrganizeDialog(
    count: Int,
    targets: List<TargetInfo>,
    defaultTargetId: String = "",
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var chosenTargetId by remember(targets, defaultTargetId) {
        mutableStateOf(
            targets.firstOrNull { it.id == defaultTargetId }?.id
                ?: targets.firstOrNull()?.id.orEmpty(),
        )
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("确认批量整理") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("将把已选的 $count 个文件整理到以下目标目录（按各文件保存的星级/分类/名称重命名）：")
                targets.forEach { target ->
                    Row(
                        modifier =
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable { chosenTargetId = target.id }
                                .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        RadioButton(
                            selected = chosenTargetId == target.id,
                            onClick = { chosenTargetId = target.id },
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "${target.name} (${if (target.mode == "copy") "复制" else "移动"})",
                                fontWeight = FontWeight.Medium,
                            )
                            Text(
                                text = target.path,
                                style = MaterialTheme.typography.labelSmall,
                                color = ReelMuted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(
                onClick = { onConfirm(chosenTargetId) },
                enabled = chosenTargetId.isNotBlank(),
            ) {
                Text("开始整理")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}

@Composable
private fun DirectoryRow(
    name: String,
    onClick: () -> Unit,
) {
    Surface(
        shape = RoundedCornerShape(12.dp),
        color = ReelSurface,
        modifier =
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .clickable(onClick = onClick),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(
                imageVector = Icons.Filled.Folder,
                contentDescription = null,
                tint = ReelStar,
                modifier = Modifier.size(24.dp),
            )
            Text(
                text = name,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun MediaItemRow(
    item: MediaItem,
    checked: Boolean,
    selectionMode: Boolean,
    onToggleCheck: () -> Unit,
    onPlay: () -> Unit,
) {
    Surface(
        shape = RoundedCornerShape(12.dp),
        color = if (checked) ReelAccent.copy(alpha = 0.22f) else ReelSurface,
        modifier =
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .clickable(onClick = if (selectionMode) onToggleCheck else onPlay),
    ) {
        Row(
            modifier = Modifier.padding(start = 4.dp, end = 10.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Checkbox(
                checked = checked,
                onCheckedChange = { onToggleCheck() },
            )
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = item.displayTitle,
                    style = MaterialTheme.typography.bodyLarge,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = formatFileSize(item.size),
                        style = MaterialTheme.typography.labelSmall,
                        color = ReelMuted,
                    )
                    if (item.duration > 0) {
                        Text(
                            text = formatDurationSec(item.duration),
                            style = MaterialTheme.typography.labelSmall,
                            color = ReelMuted,
                        )
                    }
                    if (item.orgTag.isNotBlank()) {
                        Surface(
                            color = ReelSurfaceVariant,
                            shape = RoundedCornerShape(6.dp),
                        ) {
                            Text(
                                text = item.orgTag,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            )
                        }
                    }
                    if (item.watched) {
                        Icon(
                            imageVector = Icons.Filled.CheckCircle,
                            contentDescription = "已看",
                            tint = ReelWatched,
                            modifier = Modifier.size(14.dp),
                        )
                    }
                }
            }
            if (item.rating > 0) {
                Surface(
                    color = ReelStar.copy(alpha = 0.16f),
                    shape = RoundedCornerShape(999.dp),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Filled.Star,
                            contentDescription = null,
                            tint = ReelStar,
                            modifier = Modifier.size(14.dp),
                        )
                        Text(
                            text = "${item.rating}",
                            color = ReelStar,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                        )
                    }
                }
            }
            if (selectionMode) {
                IconButton(onClick = onPlay, modifier = Modifier.size(34.dp)) {
                    Icon(
                        imageVector = Icons.Filled.PlayArrow,
                        contentDescription = "播放",
                        tint = ReelAccent,
                    )
                }
            }
        }
    }
}

fun formatFileSize(bytes: Long): String {
    if (bytes <= 0L) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var v = bytes.toDouble()
    var idx = 0
    while (v >= 1024.0 && idx < units.lastIndex) {
        v /= 1024.0
        idx++
    }
    return if (idx == 0) "$bytes B" else String.format(Locale.US, "%.1f %s", v, units[idx])
}

fun formatDurationSec(sec: Double): String {
    val total = sec.toLong().coerceAtLeast(0L)
    val h = total / 3600
    val m = (total % 3600) / 60
    val s = total % 60
    return if (h > 0) {
        String.format(Locale.US, "%d:%02d:%02d", h, m, s)
    } else {
        String.format(Locale.US, "%02d:%02d", m, s)
    }
}
