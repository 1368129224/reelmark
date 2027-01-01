package com.reelmark.android.data

import com.reelmark.android.data.api.ReelmarkClient
import com.reelmark.android.data.model.BatchMediaRequest
import com.reelmark.android.data.model.BrowseResponse
import com.reelmark.android.data.model.DirBrowseRequest
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirRequest
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.data.model.DurationRequest
import com.reelmark.android.data.model.LoginRequest
import com.reelmark.android.data.model.MediaItem
import com.reelmark.android.data.model.OrgMetaRequest
import com.reelmark.android.data.model.OrganizeBatch
import com.reelmark.android.data.model.OrganizeConfigDto
import com.reelmark.android.data.model.OrganizeRunRequest
import com.reelmark.android.data.model.PathTestResult
import com.reelmark.android.data.model.PlaybackConfigDto
import com.reelmark.android.data.model.ProgressRequest
import com.reelmark.android.data.model.RatingRequest
import com.reelmark.android.data.model.RefreshRequest
import com.reelmark.android.data.model.ScanRequest
import com.reelmark.android.data.model.ServerInfo
import com.reelmark.android.data.model.SettingsResponse
import com.reelmark.android.data.model.SettingsUpdateRequest
import com.reelmark.android.data.model.SettingsUpdateResponse
import com.reelmark.android.data.model.SourceConfigDto
import com.reelmark.android.data.model.SourceStat
import com.reelmark.android.data.model.TargetConfigDto
import com.reelmark.android.data.model.TargetInfo
import com.reelmark.android.data.model.TestPathsRequest
import com.reelmark.android.data.model.TokenResponse
import com.reelmark.android.data.model.WatchedRequest
import com.reelmark.android.data.model.deriveDefaultTag
import com.reelmark.android.data.model.deriveDefaultTitle
import okhttp3.OkHttpClient

class ReelmarkRepository(
    serverUrl: String,
    initialToken: String = "",
) {
    @Volatile
    private var token: String = initialToken

    private var client: ReelmarkClient = ReelmarkClient(serverUrl) { token }

    val serverUrl: String
        get() = client.normalizedBaseUrl

    val okHttpClient: OkHttpClient
        get() = client.okHttpClient

    fun updateSession(
        serverUrl: String,
        newToken: String,
    ) {
        token = newToken
        client = ReelmarkClient(serverUrl) { token }
    }

    fun streamUrl(mediaId: Long): String = client.streamUrl(mediaId)

    fun hlsUrl(
        mediaId: Long,
        profile: String,
    ): String = client.hlsUrl(mediaId, profile)

    suspend fun stopHls(
        mediaId: Long,
        profile: String,
    ) {
        runCatching { client.api.stopHls(mediaId, profile) }
    }

    fun formatError(t: Throwable): String = client.parseError(t)

    suspend fun testConnection(targetUrl: String): ServerInfo {
        val probe = ReelmarkClient(targetUrl) { "" }
        return probe.api.info()
    }

    suspend fun login(
        targetUrl: String,
        username: String,
        password: String,
    ): TokenResponse {
        val loginClient = ReelmarkClient(targetUrl) { "" }
        val res = loginClient.api.login(LoginRequest(username = username, password = password, ttlDays = 30))
        updateSession(targetUrl, res.token)
        return res
    }

    suspend fun verifySession() = client.api.me()

    suspend fun listSources(): List<SourceStat> = client.api.sources()

    suspend fun listTargets(): List<TargetInfo> = client.api.targets()

    suspend fun batchSetWatched(
        ids: List<Long>,
        watched: Boolean,
    ): Int =
        client.api
            .batchMedia(BatchMediaRequest(ids = ids, action = "watched", watched = watched))
            .updated

    suspend fun batchRate(
        ids: List<Long>,
        stars: Int,
    ): Int {
        val clamped = stars.coerceIn(0, 5)
        val updated =
            client.api
                .batchMedia(BatchMediaRequest(ids = ids, action = "rate", stars = clamped))
                .updated
        if (clamped in 1..5) {
            runCatching { client.api.batchMedia(BatchMediaRequest(ids = ids, action = "watched", watched = true)) }
        }
        return updated
    }

    suspend fun runOrganize(
        targetId: String,
        ids: List<Long>,
    ): Long =
        client.api
            .runOrganize(OrganizeRunRequest(targetId = targetId, ids = ids, confirm = true))
            .batchId

    suspend fun getOrganizeBatch(batchId: Long): OrganizeBatch = client.api.getOrganizeBatch(batchId).batch

    suspend fun getSettings(): SettingsResponse = client.api.getSettings()

    suspend fun updateSettings(
        organize: OrganizeConfigDto,
        playback: PlaybackConfigDto,
    ): SettingsUpdateResponse = client.api.updateSettings(SettingsUpdateRequest(organize = organize, playback = playback))

    suspend fun updateSources(sources: List<SourceConfigDto>): SettingsUpdateResponse =
        client.api.updateSettings(SettingsUpdateRequest(sources = sources))

    suspend fun updateTargets(targets: List<TargetConfigDto>): SettingsUpdateResponse =
        client.api.updateSettings(SettingsUpdateRequest(targets = targets))

    suspend fun browseDirs(
        root: String,
        sub: String = "",
    ): DirBrowseResponse = client.api.browseDirs(DirBrowseRequest(root = root, sub = sub))

    suspend fun mkdirDir(
        root: String,
        name: String,
        sub: String = "",
    ): DirMkdirResponse = client.api.mkdirDir(DirMkdirRequest(root = root, sub = sub, name = name))

    suspend fun testPaths(
        sources: List<SourceConfigDto>,
        targets: List<TargetConfigDto>,
    ): List<PathTestResult> = client.api.testPaths(TestPathsRequest(sources = sources, targets = targets)).results

    suspend fun triggerScan(sourceId: String = ""): Long = client.api.triggerScan(ScanRequest(source = sourceId)).scanId

    suspend fun refreshToken(ttlDays: Int = 30): TokenResponse {
        val res = client.api.refresh(RefreshRequest(ttlDays = ttlDays))
        if (res.token.isNotBlank()) {
            updateSession(serverUrl, res.token)
        }
        return res
    }

    suspend fun browse(
        sourceId: String,
        path: String = "",
        query: String = "",
        filter: String = "",
        sort: String = "name",
        order: String = "asc",
        page: Int = 1,
        pageSize: Int = 200,
    ): BrowseResponse =
        client.api.browse(
            source = sourceId,
            path = path,
            q = query,
            filter = filter,
            sort = sort,
            dir = order,
            page = page,
            pageSize = pageSize,
        )

    /**
     * Persists star rating. When rating 1..5 stars, mirrors the Web UX by ensuring per-file
     * organise metadata (tag + title) is persisted without overwriting custom values and marking
     * the file as watched. Clearing to 0 stars only resets the rating.
     */
    suspend fun rateMedia(
        item: MediaItem,
        stars: Int,
    ): MediaItem {
        val clamped = stars.coerceIn(0, 5)
        client.api.rate(item.id, RatingRequest(clamped))
        if (clamped == 0) {
            return item.copy(rating = 0)
        }
        val tag = item.orgTag.ifBlank { deriveDefaultTag(item.relPath) }
        val title = item.title.takeIf { it.isNotBlank() && it != "未命名" } ?: deriveDefaultTitle(item.name)
        val metaRes =
            runCatching {
                client.api.updateOrgMeta(item.id, OrgMetaRequest(tag = tag, name = title))
            }.getOrNull()
        var watched = item.watched
        if (!watched) {
            val wRes = runCatching { client.api.setWatched(item.id, WatchedRequest(true)) }.getOrNull()
            if (wRes?.ok == true) watched = true
        }
        return item.copy(
            rating = clamped,
            orgTag = metaRes?.orgTag?.ifBlank { tag } ?: tag,
            title = metaRes?.title?.ifBlank { title } ?: title,
            watched = watched,
        )
    }

    suspend fun updateOrgMeta(
        item: MediaItem,
        tag: String,
        title: String,
    ): MediaItem {
        val res = client.api.updateOrgMeta(item.id, OrgMetaRequest(tag = tag.trim(), name = title.trim()))
        var watched = item.watched
        if (!watched) {
            val wRes = runCatching { client.api.setWatched(item.id, WatchedRequest(true)) }.getOrNull()
            if (wRes?.ok == true) watched = true
        }
        return item.copy(
            orgTag = res.orgTag,
            title = res.title,
            watched = watched,
        )
    }

    suspend fun toggleWatched(
        item: MediaItem,
        watched: Boolean,
    ): MediaItem {
        client.api.setWatched(item.id, WatchedRequest(watched))
        return item.copy(watched = watched, position = if (watched) item.position else 0.0)
    }

    suspend fun deleteMedia(mediaId: Long) {
        client.api.deleteMedia(mediaId, confirm = 1)
    }

    suspend fun reportProgress(
        mediaId: Long,
        positionSec: Double,
        durationSec: Double,
        ended: Boolean = false,
        playing: Boolean = false,
    ): Boolean {
        val res =
            client.api.reportProgress(
                mediaId,
                ProgressRequest(
                    position = positionSec.coerceAtLeast(0.0),
                    duration = durationSec.coerceAtLeast(0.0),
                    ended = ended,
                    playing = playing,
                ),
            )
        return res.watched
    }

    suspend fun reportDuration(
        mediaId: Long,
        durationSec: Double,
        width: Int,
        height: Int,
    ) {
        if (durationSec <= 0 && width <= 0 && height <= 0) return
        runCatching {
            client.api.reportDuration(
                mediaId,
                DurationRequest(
                    duration = durationSec.coerceAtLeast(0.0),
                    width = width.coerceAtLeast(0),
                    height = height.coerceAtLeast(0),
                ),
            )
        }
    }
}
