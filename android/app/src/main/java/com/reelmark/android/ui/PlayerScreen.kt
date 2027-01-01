package com.reelmark.android.ui

import android.net.Uri
import android.view.ViewGroup
import androidx.activity.compose.BackHandler
import androidx.annotation.OptIn
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.VerticalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.DriveFileMove
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.FastForward
import androidx.compose.material.icons.filled.FastRewind
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.StarOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.media3.common.PlaybackException
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.VideoSize
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import com.reelmark.android.data.model.MediaItem
import com.reelmark.android.ui.theme.ReelAccent
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelMuted
import com.reelmark.android.ui.theme.ReelStar
import com.reelmark.android.ui.theme.ReelSurface
import com.reelmark.android.ui.theme.ReelWatched
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import androidx.media3.common.MediaItem as ExoMediaItem

@OptIn(UnstableApi::class)
@kotlin.OptIn(ExperimentalFoundationApi::class)
@Composable
fun PlayerScreen(
    state: ReelmarkUiState,
    okHttpClient: OkHttpClient,
    streamUrlFor: (Long, String) -> String,
    onPageChanged: (Int) -> Unit,
    onRate: (MediaItem, Int, (() -> Unit)?) -> Unit,
    onToggleWatched: (MediaItem) -> Unit,
    onDelete: (MediaItem) -> Unit,
    onOrganize: (MediaItem, String) -> Unit,
    onUpdateOrgMeta: (MediaItem, String, String) -> Unit,
    onReportProgress: (Long, Double, Double, Boolean, Boolean) -> Unit,
    onReportDuration: (Long, Double, Int, Int) -> Unit,
    onToggleAutoAdvance: () -> Unit,
    onCycleSpeed: () -> Unit,
    onToggleTranscode: (Boolean) -> Unit,
    onSetQuality: (String) -> Unit,
    onStopHls: (Long, String) -> Unit,
    onToggleLoop: () -> Unit,
    onClearToast: () -> Unit,
    onBack: () -> Unit,
) {
    val items = state.items
    if (items.isEmpty()) {
        LaunchedEffect(Unit) { onBack() }
        return
    }

    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()

    val pagerState =
        rememberPagerState(
            initialPage = state.playerStartIndex.coerceIn(0, items.lastIndex),
            pageCount = { items.size },
        )

    var isPlaying by remember { mutableStateOf(false) }
    var isBuffering by remember { mutableStateOf(true) }
    var playbackError by remember { mutableStateOf<String?>(null) }
    var currentPositionMs by remember { mutableLongStateOf(0L) }
    var durationMs by remember { mutableLongStateOf(0L) }
    var isSeeking by remember { mutableStateOf(false) }
    var seekSliderFraction by remember { mutableFloatStateOf(0f) }
    var dragPreviewPosMs by remember { mutableLongStateOf(-1L) }
    var hudVisible by remember { mutableStateOf(true) }
    var deleteConfirmTarget by remember { mutableStateOf<MediaItem?>(null) }
    var organizeTarget by remember { mutableStateOf<MediaItem?>(null) }
    var dragDeltaSec by remember { mutableLongStateOf(0L) }
    var quickSeekHint by remember { mutableStateOf<String?>(null) }
    var rateBurstStars by remember { mutableStateOf<Int?>(null) }
    var activeMediaId by remember { mutableLongStateOf(-1L) }
    var activeQuality by remember { mutableStateOf(state.streamQuality) }
    var qualityMenuExpanded by remember { mutableStateOf(false) }
    var editMetaTarget by remember { mutableStateOf<MediaItem?>(null) }
    var liveResolution by remember { mutableStateOf("") }

    val exoPlayer =
        remember(okHttpClient) {
            val dataSourceFactory = OkHttpDataSource.Factory(okHttpClient)
            ExoPlayer
                .Builder(context)
                .setMediaSourceFactory(DefaultMediaSourceFactory(dataSourceFactory))
                .build()
                .apply {
                    playWhenReady = true
                }
        }

    fun flushCurrentProgress(ended: Boolean = false) {
        val mid = activeMediaId
        if (mid <= 0L) return
        val posSec = (exoPlayer.currentPosition.coerceAtLeast(0L)) / 1000.0
        val durSec = (exoPlayer.duration.takeIf { it > 0L } ?: 0L) / 1000.0
        if (posSec > 0.2 || ended) {
            onReportProgress(mid, posSec, durSec, ended, exoPlayer.isPlaying)
        }
    }

    BackHandler {
        flushCurrentProgress()
        onBack()
    }

    // Apply speed & repeat mode changes immediately.
    LaunchedEffect(state.playbackSpeed) {
        exoPlayer.playbackParameters = PlaybackParameters(state.playbackSpeed)
    }
    LaunchedEffect(state.loopEnabled) {
        exoPlayer.repeatMode = if (state.loopEnabled) Player.REPEAT_MODE_ONE else Player.REPEAT_MODE_OFF
    }

    // Attach ExoPlayer listener + lifecycle pause/dispose handling.
    DisposableEffect(exoPlayer, lifecycleOwner) {
        val listener =
            object : Player.Listener {
                override fun onIsPlayingChanged(playing: Boolean) {
                    isPlaying = playing
                }

                override fun onPlaybackStateChanged(playbackState: Int) {
                    isBuffering = playbackState == Player.STATE_BUFFERING
                    if (playbackState == Player.STATE_READY) {
                        playbackError = null
                        val dur = exoPlayer.duration.coerceAtLeast(0L)
                        durationMs = dur
                        val mid = activeMediaId
                        val vs = exoPlayer.videoSize
                        if (vs.width > 0 && vs.height > 0) {
                            liveResolution = "${vs.width}×${vs.height}"
                        }
                        if (mid > 0L && (dur > 0L || vs.width > 0)) {
                            onReportDuration(mid, dur / 1000.0, vs.width, vs.height)
                        }
                    } else if (playbackState == Player.STATE_ENDED) {
                        flushCurrentProgress(ended = true)
                    }
                }

                override fun onVideoSizeChanged(videoSize: VideoSize) {
                    if (videoSize.width > 0 && videoSize.height > 0) {
                        liveResolution = "${videoSize.width}×${videoSize.height}"
                    }
                }

                override fun onPlayerError(error: PlaybackException) {
                    isBuffering = false
                    playbackError = "播放失败：${error.errorCodeName}"
                }
            }
        exoPlayer.addListener(listener)

        val lifecycleObserver =
            LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_PAUSE) {
                    flushCurrentProgress()
                    exoPlayer.pause()
                }
            }
        lifecycleOwner.lifecycle.addObserver(lifecycleObserver)

        onDispose {
            flushCurrentProgress()
            if (activeMediaId > 0L && activeQuality != "orig") {
                onStopHls(activeMediaId, activeQuality)
            }
            lifecycleOwner.lifecycle.removeObserver(lifecycleObserver)
            exoPlayer.removeListener(listener)
            exoPlayer.release()
        }
    }

    // Load & autoplay when settled page, current item, or stream quality changes.
    val settledIdx = pagerState.settledPage.coerceIn(0, items.lastIndex)
    val settledItemId = items[settledIdx].id
    LaunchedEffect(settledIdx, settledItemId, state.streamQuality) {
        val item = items[settledIdx]
        onPageChanged(settledIdx)
        val quality = state.streamQuality
        if (activeMediaId != item.id || activeQuality != quality) {
            val sameMedia = activeMediaId == item.id
            val resumeMs = if (sameMedia) exoPlayer.currentPosition.coerceAtLeast(0L) else 0L
            flushCurrentProgress()
            if (activeMediaId > 0L && activeQuality != "orig") {
                onStopHls(activeMediaId, activeQuality)
            }
            exoPlayer.stop()
            activeMediaId = item.id
            activeQuality = quality
            playbackError = null
            isBuffering = true
            if (!sameMedia) {
                currentPositionMs = 0L
                durationMs = (item.duration * 1000.0).toLong().coerceAtLeast(0L)
                liveResolution = item.resolutionText
            }

            val mediaItem = ExoMediaItem.fromUri(Uri.parse(streamUrlFor(item.id, quality)))
            exoPlayer.setMediaItem(mediaItem)
            exoPlayer.prepare()
            if (sameMedia && resumeMs > 1000L) {
                exoPlayer.seekTo(resumeMs)
            } else if (!sameMedia && item.position > 2.0 && (item.duration <= 0.0 || item.position < item.duration * 0.95)) {
                exoPlayer.seekTo((item.position * 1000.0).toLong())
            }
            exoPlayer.playWhenReady = true
            exoPlayer.play()
        }
    }

    // Smooth UI progress ticker + periodic backend progress reporting every ~3s while playing.
    LaunchedEffect(exoPlayer) {
        var tickCount = 0
        while (true) {
            val pos = exoPlayer.currentPosition.coerceAtLeast(0L)
            val dur = exoPlayer.duration.takeIf { it > 0L } ?: durationMs
            currentPositionMs = pos
            if (dur > 0L) durationMs = dur
            if (!isSeeking && dur > 0L) {
                seekSliderFraction = (pos.toFloat() / dur.toFloat()).coerceIn(0f, 1f)
            }
            tickCount++
            if (exoPlayer.isPlaying && tickCount % 10 == 0) {
                flushCurrentProgress(ended = false)
            }
            delay(300L)
        }
    }

    // Auto-dismiss transient toast & feedback overlays.
    LaunchedEffect(state.toastMessage) {
        if (state.toastMessage != null) {
            delay(1800L)
            onClearToast()
        }
    }
    LaunchedEffect(quickSeekHint) {
        if (quickSeekHint != null) {
            delay(650L)
            quickSeekHint = null
        }
    }
    LaunchedEffect(rateBurstStars) {
        if (rateBurstStars != null) {
            delay(650L)
            rateBurstStars = null
        }
    }

    fun jumpToPage(target: Int) {
        val clamped = target.coerceIn(0, items.lastIndex)
        if (clamped != pagerState.currentPage) {
            scope.launch { pagerState.animateScrollToPage(clamped) }
        }
    }

    Box(
        modifier =
            Modifier
                .fillMaxSize()
                .background(Color.Black),
    ) {
        VerticalPager(
            state = pagerState,
            beyondBoundsPageCount = 1,
            modifier = Modifier.fillMaxSize(),
        ) { page ->
            val item = items[page]
            val isCurrentPage = page == pagerState.settledPage

            Box(
                modifier =
                    Modifier
                        .fillMaxSize()
                        .background(Color.Black)
                        .pointerInput(isCurrentPage, activeMediaId) {
                            if (!isCurrentPage) return@pointerInput
                            var startPosMs = 0L
                            var totalDurMs = 0L
                            var accumPx = 0f
                            detectHorizontalDragGestures(
                                onDragStart = {
                                    totalDurMs = exoPlayer.duration.takeIf { it > 0L } ?: durationMs
                                    if (totalDurMs <= 0L) return@detectHorizontalDragGestures
                                    startPosMs = exoPlayer.currentPosition.coerceIn(0L, totalDurMs)
                                    accumPx = 0f
                                    isSeeking = true
                                    dragPreviewPosMs = startPosMs
                                    dragDeltaSec = 0L
                                },
                                onHorizontalDrag = { change, dragAmount ->
                                    if (totalDurMs <= 0L) return@detectHorizontalDragGestures
                                    change.consume()
                                    accumPx += dragAmount
                                    val widthPx = size.width.coerceAtLeast(1).toFloat()
                                    val spanMs = totalDurMs.coerceAtMost(120_000L)
                                    val deltaMs = (accumPx / widthPx * spanMs).toLong()
                                    val targetMs = (startPosMs + deltaMs).coerceIn(0L, totalDurMs)
                                    dragPreviewPosMs = targetMs
                                    dragDeltaSec = (targetMs - startPosMs) / 1000L
                                    currentPositionMs = targetMs
                                    seekSliderFraction = (targetMs.toFloat() / totalDurMs.toFloat()).coerceIn(0f, 1f)
                                },
                                onDragEnd = {
                                    if (dragPreviewPosMs >= 0L) {
                                        exoPlayer.seekTo(dragPreviewPosMs)
                                    }
                                    dragPreviewPosMs = -1L
                                    dragDeltaSec = 0L
                                    isSeeking = false
                                },
                                onDragCancel = {
                                    dragPreviewPosMs = -1L
                                    dragDeltaSec = 0L
                                    isSeeking = false
                                },
                            )
                        }.pointerInput(isCurrentPage, activeMediaId) {
                            if (!isCurrentPage) return@pointerInput
                            detectTapGestures(
                                onTap = {
                                    if (exoPlayer.isPlaying) {
                                        exoPlayer.pause()
                                    } else {
                                        if (exoPlayer.playbackState == Player.STATE_ENDED) {
                                            exoPlayer.seekTo(0L)
                                        }
                                        exoPlayer.play()
                                    }
                                },
                                onDoubleTap = { offset ->
                                    val dur = exoPlayer.duration.takeIf { it > 0L } ?: durationMs
                                    if (dur <= 0L) return@detectTapGestures
                                    val forward = offset.x >= size.width / 2f
                                    val delta = if (forward) 10_000L else -10_000L
                                    val target = (exoPlayer.currentPosition + delta).coerceIn(0L, dur)
                                    exoPlayer.seekTo(target)
                                    currentPositionMs = target
                                    seekSliderFraction = (target.toFloat() / dur.toFloat()).coerceIn(0f, 1f)
                                    quickSeekHint = if (forward) "+10s ⏩" else "⏪ -10s"
                                },
                            )
                        },
                contentAlignment = Alignment.Center,
            ) {
                if (isCurrentPage) {
                    AndroidView(
                        factory = { ctx ->
                            PlayerView(ctx).apply {
                                useController = false
                                resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                                layoutParams =
                                    ViewGroup.LayoutParams(
                                        ViewGroup.LayoutParams.MATCH_PARENT,
                                        ViewGroup.LayoutParams.MATCH_PARENT,
                                    )
                                player = exoPlayer
                            }
                        },
                        update = { view ->
                            if (view.player !== exoPlayer) {
                                view.player = exoPlayer
                            }
                        },
                        modifier = Modifier.fillMaxSize(),
                    )

                    if (isBuffering && playbackError == null) {
                        CircularProgressIndicator(color = Color.White)
                    }

                    if (rateBurstStars != null) {
                        val s = rateBurstStars ?: 0
                        Surface(
                            color = Color.Black.copy(alpha = 0.78f),
                            shape = RoundedCornerShape(18.dp),
                        ) {
                            Column(
                                modifier = Modifier.padding(horizontal = 22.dp, vertical = 14.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                    for (i in 1..5) {
                                        Icon(
                                            imageVector = if (i <= s) Icons.Filled.Star else Icons.Outlined.StarOutline,
                                            contentDescription = null,
                                            tint = if (i <= s) ReelStar else Color.White.copy(alpha = 0.4f),
                                            modifier = Modifier.size(28.dp),
                                        )
                                    }
                                }
                                Text(
                                    text = if (s > 0) "${s}星" else "已清除评分",
                                    color = ReelStar,
                                    style = MaterialTheme.typography.titleMedium,
                                    fontWeight = FontWeight.Bold,
                                )
                            }
                        }
                    } else if (quickSeekHint != null) {
                        Surface(
                            color = Color.Black.copy(alpha = 0.76f),
                            shape = RoundedCornerShape(16.dp),
                        ) {
                            Text(
                                text = quickSeekHint.orEmpty(),
                                color = Color.White,
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.Bold,
                                modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp),
                            )
                        }
                    } else if (dragPreviewPosMs >= 0L) {
                        Surface(
                            color = Color.Black.copy(alpha = 0.78f),
                            shape = RoundedCornerShape(16.dp),
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 18.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Icon(
                                    imageVector = if (dragDeltaSec >= 0L) Icons.Filled.FastForward else Icons.Filled.FastRewind,
                                    contentDescription = null,
                                    tint = ReelAccent,
                                    modifier = Modifier.size(28.dp),
                                )
                                Column {
                                    val deltaText = if (dragDeltaSec >= 0L) "+${dragDeltaSec}s" else "${dragDeltaSec}s"
                                    Text(
                                        text = deltaText,
                                        color = Color.White,
                                        style = MaterialTheme.typography.titleMedium,
                                        fontWeight = FontWeight.Bold,
                                    )
                                    Text(
                                        text = "${formatDurationSec(
                                            dragPreviewPosMs / 1000.0,
                                        )} / ${formatDurationSec(durationMs / 1000.0)}",
                                        color = Color.White.copy(alpha = 0.8f),
                                        style = MaterialTheme.typography.labelMedium,
                                    )
                                }
                            }
                        }
                    } else if (!isPlaying && !isBuffering && playbackError == null) {
                        Surface(
                            shape = CircleShape,
                            color = Color.Black.copy(alpha = 0.55f),
                            modifier = Modifier.size(68.dp),
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    imageVector = Icons.Filled.PlayArrow,
                                    contentDescription = "播放",
                                    tint = Color.White,
                                    modifier = Modifier.size(42.dp),
                                )
                            }
                        }
                    }

                    if (playbackError != null) {
                        Surface(
                            color = ReelSurface.copy(alpha = 0.9f),
                            shape = RoundedCornerShape(12.dp),
                        ) {
                            Column(
                                modifier = Modifier.padding(16.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Text(playbackError.orEmpty(), color = ReelDanger)
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    TextButton(
                                        onClick = {
                                            playbackError = null
                                            exoPlayer.prepare()
                                            exoPlayer.play()
                                        },
                                    ) {
                                        Text("重试播放")
                                    }
                                    if (state.capabilities.transcode && state.streamQuality == "orig") {
                                        TextButton(
                                            onClick = {
                                                playbackError = null
                                                onSetQuality("720p")
                                            },
                                        ) {
                                            Text("转码播放 (720p)")
                                        }
                                    }
                                }
                            }
                        }
                    }
                } else {
                    // Lightweight preview placeholder while vertically swiping to adjacent video.
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.padding(24.dp),
                    ) {
                        Text(
                            text = item.organizedFileName,
                            color = Color.White.copy(alpha = 0.85f),
                            style = MaterialTheme.typography.titleMedium,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = "${page + 1} / ${items.size}",
                            color = ReelMuted,
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }
        }

        // Current active item for overlay HUD
        val curIndex = pagerState.currentPage.coerceIn(0, items.lastIndex)
        val currentItem = items[curIndex]

        // Top overlay gradient + navigation + title + speed/loop controls
        Box(
            modifier =
                Modifier
                    .fillMaxWidth()
                    .align(Alignment.TopCenter)
                    .background(
                        Brush.verticalGradient(
                            colors = listOf(Color.Black.copy(alpha = 0.78f), Color.Transparent),
                        ),
                    ).safeDrawingPadding()
                    .padding(horizontal = 8.dp, vertical = 6.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(
                    onClick = {
                        flushCurrentProgress()
                        onBack()
                    },
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                        contentDescription = "返回列表",
                        tint = Color.White,
                    )
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = currentItem.organizedFileName,
                        color = Color.White,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "${curIndex + 1} / ${items.size}",
                            color = Color.White.copy(alpha = 0.8f),
                            style = MaterialTheme.typography.labelSmall,
                        )
                        if (currentItem.watched) {
                            Text(
                                text = "已看",
                                color = ReelWatched,
                                style = MaterialTheme.typography.labelSmall,
                            )
                        }
                        val res = liveResolution.ifBlank { currentItem.resolutionText }
                        if (res.isNotBlank()) {
                            Text(
                                text = res,
                                color = Color.White.copy(alpha = 0.7f),
                                style = MaterialTheme.typography.labelSmall,
                            )
                        }
                    }
                }
                if (state.capabilities.transcode) {
                    Box {
                        TextButton(onClick = { qualityMenuExpanded = true }) {
                            Text(
                                text = if (state.streamQuality == "orig") "原画" else state.streamQuality,
                                color = if (state.transcodeEnabled) ReelAccent else Color.White,
                                fontWeight = if (state.transcodeEnabled) FontWeight.Bold else FontWeight.Normal,
                            )
                        }
                        DropdownMenu(
                            expanded = qualityMenuExpanded,
                            onDismissRequest = { qualityMenuExpanded = false },
                        ) {
                            DropdownMenuItem(
                                text = {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        Text("实时转码")
                                        Switch(
                                            checked = state.transcodeEnabled,
                                            onCheckedChange = {
                                                qualityMenuExpanded = false
                                                onToggleTranscode(it)
                                            },
                                        )
                                    }
                                },
                                onClick = {
                                    qualityMenuExpanded = false
                                    onToggleTranscode(!state.transcodeEnabled)
                                },
                            )
                            HorizontalDivider()
                            listOf(
                                "orig" to "原画（直连）",
                                "1080p" to "1080p（实时转码）",
                                "720p" to "720p（实时转码）",
                                "540p" to "540p（省流转码）",
                            ).forEach { (key, label) ->
                                val selected = state.streamQuality == key
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = label,
                                            color = if (selected) ReelAccent else Color.Unspecified,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                        )
                                    },
                                    trailingIcon =
                                        if (selected) {
                                            {
                                                Icon(
                                                    imageVector = Icons.Filled.Check,
                                                    contentDescription = null,
                                                    tint = ReelAccent,
                                                    modifier = Modifier.size(18.dp),
                                                )
                                            }
                                        } else {
                                            null
                                        },
                                    onClick = {
                                        qualityMenuExpanded = false
                                        onSetQuality(key)
                                    },
                                )
                            }
                        }
                    }
                }
                TextButton(onClick = onCycleSpeed) {
                    Icon(Icons.Filled.Speed, contentDescription = "倍速", tint = Color.White, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(3.dp))
                    Text("${state.playbackSpeed}x", color = Color.White)
                }
                IconButton(onClick = onToggleLoop) {
                    Icon(
                        imageVector = Icons.Filled.Repeat,
                        contentDescription = "单视频循环",
                        tint = if (state.loopEnabled) ReelAccent else Color.White.copy(alpha = 0.7f),
                    )
                }
                IconButton(onClick = { hudVisible = !hudVisible }) {
                    Icon(
                        imageVector = if (hudVisible) Icons.Filled.Visibility else Icons.Filled.VisibilityOff,
                        contentDescription = if (hudVisible) "隐藏界面" else "显示界面",
                        tint = Color.White.copy(alpha = 0.85f),
                    )
                }
            }
        }

        // Left-side vertical quick actions: Watched / Edit Meta
        if (hudVisible) {
            Column(
                modifier =
                    Modifier
                        .align(Alignment.CenterStart)
                        .padding(start = 10.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                SideActionButton(
                    icon = if (currentItem.watched) Icons.Filled.CheckCircle else Icons.Outlined.CheckCircle,
                    label = if (currentItem.watched) "已看" else "未看",
                    tint = if (currentItem.watched) ReelWatched else Color.White,
                    onClick = { onToggleWatched(currentItem) },
                )
                SideActionButton(
                    icon = Icons.Filled.Edit,
                    label = "分类",
                    onClick = { editMetaTarget = currentItem },
                )
            }

            // Right-side vertical quick actions: Auto-advance / Organize / Delete
            Column(
                modifier =
                    Modifier
                        .align(Alignment.CenterEnd)
                        .padding(end = 10.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                SideActionButton(
                    icon = Icons.Filled.FastForward,
                    label = if (state.autoAdvanceOnRate) "自动切" else "停留",
                    tint = if (state.autoAdvanceOnRate) ReelStar else Color.White.copy(alpha = 0.8f),
                    onClick = onToggleAutoAdvance,
                )
                if (state.targets.isNotEmpty()) {
                    SideActionButton(
                        icon = Icons.AutoMirrored.Filled.DriveFileMove,
                        label = "整理",
                        tint = ReelAccent,
                        enabled = !state.batchBusy,
                        onClick = { organizeTarget = currentItem },
                    )
                }
                SideActionButton(
                    icon = Icons.Filled.Delete,
                    label = "删除",
                    tint = ReelDanger,
                    enabled = state.deletingMediaId != currentItem.id,
                    onClick = {
                        if (state.capabilities.confirmDelete) {
                            deleteConfirmTarget = currentItem
                        } else {
                            activeMediaId = -1L
                            exoPlayer.stop()
                            onDelete(currentItem)
                        }
                    },
                )
            }
        }

        // Transient Toast badge
        if (state.toastMessage != null) {
            Surface(
                color = Color.Black.copy(alpha = 0.78f),
                shape = RoundedCornerShape(20.dp),
                modifier =
                    Modifier
                        .align(Alignment.TopCenter)
                        .safeDrawingPadding()
                        .padding(top = 64.dp),
            ) {
                Text(
                    text = state.toastMessage,
                    color = Color.White,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                )
            }
        }

        // Bottom overlay: Seekbar + prominent 1-5 star Quick Rating Bar
        if (hudVisible) {
            Column(
                modifier =
                    Modifier
                        .fillMaxWidth()
                        .align(Alignment.BottomCenter)
                        .background(
                            Brush.verticalGradient(
                                colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.88f)),
                            ),
                        ).safeDrawingPadding()
                        .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                val displayPosMs =
                    if (isSeeking && durationMs > 0L) {
                        (seekSliderFraction * durationMs).toLong()
                    } else {
                        currentPositionMs
                    }
                // Seek bar & timestamps
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = formatDurationSec(displayPosMs / 1000.0),
                        color = Color.White.copy(alpha = 0.85f),
                        style = MaterialTheme.typography.labelSmall,
                    )
                    Slider(
                        value = seekSliderFraction,
                        onValueChange = { fraction ->
                            isSeeking = true
                            seekSliderFraction = fraction
                        },
                        onValueChangeFinished = {
                            if (durationMs > 0L) {
                                exoPlayer.seekTo((seekSliderFraction * durationMs).toLong())
                            }
                            isSeeking = false
                        },
                        colors =
                            SliderDefaults.colors(
                                thumbColor = Color.White,
                                activeTrackColor = ReelAccent,
                                inactiveTrackColor = Color.White.copy(alpha = 0.3f),
                            ),
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = formatDurationSec(durationMs / 1000.0),
                        color = Color.White.copy(alpha = 0.85f),
                        style = MaterialTheme.typography.labelSmall,
                    )
                }

                // Quick 1-5 Star Rating Bar
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = Color.White.copy(alpha = 0.12f),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier =
                            Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceEvenly,
                    ) {
                        for (star in 1..5) {
                            val filled = star <= currentItem.rating
                            Box(
                                modifier =
                                    Modifier
                                        .clip(CircleShape)
                                        .clickable {
                                            val nextStars = if (currentItem.rating == star) 0 else star
                                            rateBurstStars = nextStars
                                            val shouldAdvance =
                                                state.autoAdvanceOnRate && currentItem.rating != star && curIndex < items.lastIndex
                                            onRate(currentItem, star) {
                                                if (shouldAdvance) {
                                                    scope.launch {
                                                        delay(260L)
                                                        jumpToPage(curIndex + 1)
                                                    }
                                                }
                                            }
                                        }.padding(horizontal = 10.dp, vertical = 6.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    Icon(
                                        imageVector = if (filled) Icons.Filled.Star else Icons.Outlined.StarOutline,
                                        contentDescription = "${star}星",
                                        tint = if (filled) ReelStar else Color.White.copy(alpha = 0.72f),
                                        modifier = Modifier.size(32.dp),
                                    )
                                    Text(
                                        text = "$star",
                                        color = if (filled) ReelStar else Color.White.copy(alpha = 0.6f),
                                        style = MaterialTheme.typography.labelSmall,
                                    )
                                }
                            }
                        }
                    }
                }

                Text(
                    text = "上下滑切视频 · 左右滑/双击快进快退 · 点星快速打分",
                    color = Color.White.copy(alpha = 0.55f),
                    style = MaterialTheme.typography.labelSmall,
                    modifier = Modifier.align(Alignment.CenterHorizontally),
                )
            }
        }
    }

    // Permanent delete confirmation modal (prevents accidental disk deletion)
    deleteConfirmTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { deleteConfirmTarget = null },
            title = { Text("确认彻底删除") },
            text = { Text("将永久删除源文件「${target.name}」，删除后不可恢复，确定继续吗？") },
            confirmButton = {
                TextButton(
                    onClick = {
                        deleteConfirmTarget = null
                        activeMediaId = -1L
                        exoPlayer.stop()
                        onDelete(target)
                    },
                ) {
                    Text("彻底删除", color = ReelDanger)
                }
            },
            dismissButton = {
                TextButton(onClick = { deleteConfirmTarget = null }) {
                    Text("取消")
                }
            },
        )
    }

    // Single-item quick organize modal directly from PlayerScreen
    organizeTarget?.let { target ->
        val defaultTarget =
            state.targets.firstOrNull { it.id == state.capabilities.defaultTarget }
                ?: state.targets.firstOrNull()
        AlertDialog(
            onDismissRequest = { organizeTarget = null },
            title = { Text("整理当前媒体") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("落盘文件名：${target.organizedFileName}", fontWeight = FontWeight.Medium)
                    Text(
                        text = "目标目录：${defaultTarget?.name ?: "默认目标"}",
                        color = ReelMuted,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = defaultTarget != null,
                    onClick = {
                        val tid = defaultTarget?.id.orEmpty()
                        organizeTarget = null
                        if (tid.isNotBlank()) {
                            onOrganize(target, tid)
                        }
                    },
                ) {
                    Text("开始整理")
                }
            },
            dismissButton = {
                TextButton(onClick = { organizeTarget = null }) {
                    Text("取消")
                }
            },
        )
    }

    // Quick Tag & Title editor modal
    editMetaTarget?.let { target ->
        EditOrgMetaDialog(
            item = target,
            onDismiss = { editMetaTarget = null },
            onConfirm = { tag, title ->
                onUpdateOrgMeta(target, tag, title)
                editMetaTarget = null
            },
        )
    }
}

@Composable
private fun SideActionButton(
    icon: ImageVector,
    label: String,
    tint: Color = Color.White,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier =
            Modifier
                .clip(RoundedCornerShape(12.dp))
                .clickable(enabled = enabled, onClick = onClick)
                .padding(horizontal = 6.dp, vertical = 4.dp),
    ) {
        Surface(
            shape = CircleShape,
            color = Color.Black.copy(alpha = if (enabled) 0.52f else 0.25f),
            modifier = Modifier.size(44.dp),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = icon,
                    contentDescription = label,
                    tint = if (enabled) tint else Color.White.copy(alpha = 0.3f),
                    modifier = Modifier.size(24.dp),
                )
            }
        }
        Spacer(Modifier.height(2.dp))
        Text(
            text = label,
            color = if (enabled) Color.White.copy(alpha = 0.9f) else Color.White.copy(alpha = 0.35f),
            style = MaterialTheme.typography.labelSmall,
        )
    }
}

@Composable
private fun EditOrgMetaDialog(
    item: MediaItem,
    onDismiss: () -> Unit,
    onConfirm: (String, String) -> Unit,
) {
    var tag by remember(item.id) { mutableStateOf(item.effectiveTag) }
    var title by remember(item.id) { mutableStateOf(item.displayTitle) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("编辑分类与名称") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = tag,
                    onValueChange = { tag = it },
                    label = { Text("分类 (Tag)") },
                    singleLine = true,
                )
                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it },
                    label = { Text("名称") },
                    singleLine = true,
                )
            }
        },
        confirmButton = {
            TextButton(onClick = { onConfirm(tag, title) }) {
                Text("保存")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}
