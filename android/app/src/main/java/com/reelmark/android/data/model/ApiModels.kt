package com.reelmark.android.data.model

import com.google.gson.annotations.SerializedName

data class ServerInfo(
    val name: String = "",
    val version: String = "",
    @SerializedName("api_version") val apiVersion: String = "",
    val auth: List<String> = emptyList(),
)

data class LoginRequest(
    val username: String,
    val password: String,
    @SerializedName("ttl_days") val ttlDays: Int = 30,
)

data class RefreshRequest(
    @SerializedName("ttl_days") val ttlDays: Int = 30,
)

data class TokenResponse(
    val ok: Boolean = false,
    val username: String = "",
    val token: String = "",
    @SerializedName("token_type") val tokenType: String = "Bearer",
    @SerializedName("expires_at") val expiresAt: Long = 0L,
)

data class Capabilities(
    val transcode: Boolean = false,
    @SerializedName("confirm_delete") val confirmDelete: Boolean = true,
    @SerializedName("confirm_organize") val confirmOrganize: Boolean = true,
    @SerializedName("default_target") val defaultTarget: String = "",
    val sse: Boolean = true,
)

data class MeResponse(
    val username: String = "",
    val version: String = "",
    @SerializedName("api_version") val apiVersion: String = "",
    @SerializedName("auth_method") val authMethod: String = "",
    @SerializedName("ui_theme") val uiTheme: String = "auto",
    val capabilities: Capabilities = Capabilities(),
)

data class SourceStat(
    val id: String = "",
    val name: String = "",
    val path: String = "",
    val enabled: Boolean = true,
    val total: Int = 0,
    val watched: Int = 0,
    val rated: Int = 0,
    @SerializedName("watched_unrated") val watchedUnrated: Int = 0,
    val missing: Int = 0,
)

data class MediaItem(
    val id: Long = 0L,
    @SerializedName("source_id") val sourceId: String = "",
    @SerializedName("rel_path") val relPath: String = "",
    val name: String = "",
    val title: String = "",
    val size: Long = 0L,
    val mtime: Long = 0L,
    val ext: String = "",
    val kind: String = "video",
    val duration: Double = 0.0,
    val width: Int = 0,
    val height: Int = 0,
    val rating: Int = 0,
    val watched: Boolean = false,
    @SerializedName("watched_at") val watchedAt: Long = 0L,
    @SerializedName("rated_at") val ratedAt: Long = 0L,
    @SerializedName("org_tag") val orgTag: String = "",
    @SerializedName("org_stars") val orgStars: Int = 0,
    val position: Double = 0.0,
    val status: String = "present",
    val organized: Boolean = false,
    @SerializedName("organized_to") val organizedTo: String = "",
) {
    val displayTitle: String
        get() = title.takeIf { it.isNotBlank() && it != "未命名" } ?: deriveDefaultTitle(name)

    val effectiveTag: String
        get() = orgTag.takeIf { it.isNotBlank() } ?: deriveDefaultTag(relPath)

    val organizedFileName: String
        get() {
            val starLabel = if (rating > 0) "${rating}星" else "0星"
            val suffix = ext.takeIf { it.isNotBlank() } ?: ""
            return "$starLabel-$effectiveTag-$displayTitle$suffix"
        }

    val resolutionText: String
        get() = if (width > 0 && height > 0) "$width×$height" else ""
}

data class BrowseResponse(
    val dir: String = "",
    val breadcrumb: List<String> = emptyList(),
    val dirs: List<String> = emptyList(),
    val items: List<MediaItem> = emptyList(),
    val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 200,
    val total: Int = 0,
)

data class RatingRequest(
    val stars: Int,
)

data class RatingResponse(
    val ok: Boolean = false,
    val stars: Int = 0,
)

data class OrgMetaRequest(
    val tag: String,
    val name: String,
    val stars: Int? = null,
    val suffix: Boolean = false,
)

data class OrgMetaResponse(
    val ok: Boolean = false,
    @SerializedName("org_tag") val orgTag: String = "",
    @SerializedName("org_stars") val orgStars: Int = 0,
    val title: String = "",
)

data class WatchedRequest(
    val watched: Boolean,
)

data class WatchedResponse(
    val ok: Boolean = false,
    val watched: Boolean = false,
)

data class ProgressRequest(
    val position: Double,
    val duration: Double,
    val width: Int = 0,
    val height: Int = 0,
    val ended: Boolean = false,
    val playing: Boolean = false,
)

data class ProgressResponse(
    val ok: Boolean = false,
    val watched: Boolean = false,
    val position: Double = 0.0,
)

data class DurationRequest(
    val duration: Double,
    val width: Int,
    val height: Int,
)

data class SimpleOkResponse(
    val ok: Boolean = false,
)

data class BatchMediaRequest(
    val ids: List<Long>,
    val action: String,
    val watched: Boolean? = null,
    val stars: Int? = null,
)

data class BatchMediaResponse(
    val ok: Boolean = false,
    val updated: Int = 0,
)

data class TargetInfo(
    val id: String = "",
    val name: String = "",
    val path: String = "",
    val root: String = "",
    val mode: String = "move",
    @SerializedName("on_conflict") val onConflict: String = "rename",
    val template: String = "",
    @SerializedName("subdir_template") val subdirTemplate: String = "",
    val exists: Boolean = true,
)

data class OrganizeRunRequest(
    @SerializedName("target_id") val targetId: String,
    val ids: List<Long>,
    val confirm: Boolean = true,
)

data class OrganizeRunResponse(
    @SerializedName("batch_id") val batchId: Long = 0L,
)

data class OrganizeBatch(
    val id: Long = 0L,
    @SerializedName("target_id") val targetId: String = "",
    val mode: String = "move",
    @SerializedName("ok_count") val okCount: Int = 0,
    @SerializedName("fail_count") val failCount: Int = 0,
    val status: String = "",
)

data class BatchDetailResponse(
    val batch: OrganizeBatch = OrganizeBatch(),
)

data class SourceConfigDto(
    val id: String = "",
    val name: String = "",
    val path: String = "",
    val enabled: Boolean = true,
    val exclude: List<String> = listOf("@eaDir", ".*"),
)

data class TargetConfigDto(
    val id: String = "",
    val name: String = "",
    val path: String = "",
    val mode: String = "move",
    @SerializedName("on_conflict") val onConflict: String = "rename",
    val template: String = "",
    @SerializedName("subdir_template") val subdirTemplate: String = "",
)

data class OrganizeConfigDto(
    @SerializedName("default_target") val defaultTarget: String = "",
    @SerializedName("require_watched") val requireWatched: Boolean = true,
    @SerializedName("min_stars") val minStars: Int = 1,
    @SerializedName("keep_organized_in_list") val keepOrganizedInList: Boolean = true,
    @SerializedName("confirm_organize") val confirmOrganize: Boolean = true,
)

data class PlaybackConfigDto(
    @SerializedName("watched_threshold") val watchedThreshold: Double = 0.9,
    @SerializedName("save_progress") val saveProgress: Boolean = true,
    @SerializedName("reset_progress_on_unwatch") val resetProgressOnUnwatch: Boolean = true,
)

data class ServerConfigBundle(
    val sources: List<SourceConfigDto> = emptyList(),
    val targets: List<TargetConfigDto> = emptyList(),
    val organize: OrganizeConfigDto = OrganizeConfigDto(),
    val playback: PlaybackConfigDto = PlaybackConfigDto(),
)

data class HostPathInfo(
    val container: String = "",
    val host: String = "",
)

data class SettingsResponse(
    val config: ServerConfigBundle = ServerConfigBundle(),
    @SerializedName("host_paths") val hostPaths: Map<String, HostPathInfo> = emptyMap(),
)

data class SettingsUpdateRequest(
    val sources: List<SourceConfigDto>? = null,
    val targets: List<TargetConfigDto>? = null,
    val organize: OrganizeConfigDto? = null,
    val playback: PlaybackConfigDto? = null,
)

data class SettingsUpdateResponse(
    val ok: Boolean = false,
    val reloaded: Boolean = false,
    @SerializedName("scan_triggered") val scanTriggered: Boolean = false,
)

data class DirBrowseRequest(
    val root: String,
    val sub: String = "",
)

data class DirEntry(
    val name: String = "",
    val path: String = "",
    @SerializedName("abs_path") val absPath: String = "",
    @SerializedName("host_path") val hostPath: String = "",
)

data class DirBrowseResponse(
    val root: String = "",
    val path: String = "",
    @SerializedName("abs_path") val absPath: String = "",
    val parent: String = "",
    @SerializedName("host_path") val hostPath: String = "",
    val dirs: List<DirEntry> = emptyList(),
)

data class DirMkdirRequest(
    val root: String,
    val sub: String = "",
    val name: String,
)

data class DirMkdirResponse(
    val ok: Boolean = false,
    val path: String = "",
    @SerializedName("abs_path") val absPath: String = "",
    @SerializedName("host_path") val hostPath: String = "",
)

data class TestPathsRequest(
    val sources: List<SourceConfigDto>,
    val targets: List<TargetConfigDto>,
)

data class PathTestResult(
    val id: String = "",
    val kind: String = "",
    val path: String = "",
    val ok: Boolean = false,
    val message: String = "",
)

data class TestPathsResponse(
    val results: List<PathTestResult> = emptyList(),
)

data class ScanRequest(
    val source: String = "",
)

data class ScanResponse(
    @SerializedName("scan_id") val scanId: Long = 0L,
)

data class ApiErrorBody(
    val error: String? = null,
    val errors: List<String>? = null,
)

private val TELEGRAM_PREFIX_REGEX = Regex("^-?\\d+_\\d+_(?:\\d+_?)?")
private val TRAILING_INDEX_REGEX = Regex("\\s*\\(\\d+\\)$")

fun deriveDefaultTag(relPath: String): String {
    val parts = relPath.split('/').filter { it.isNotBlank() }
    return if (parts.size > 1) parts[parts.size - 2] else "未分类"
}

fun deriveDefaultTitle(fileName: String): String {
    val dot = fileName.lastIndexOf('.')
    val stem = (if (dot > 0) fileName.substring(0, dot) else fileName).trim()
    val stripped = stem.replace(TELEGRAM_PREFIX_REGEX, "").trim()
    val shortName = stripped.replace(TRAILING_INDEX_REGEX, "").trim()
    return shortName.ifBlank { stripped.ifBlank { stem.ifBlank { "未命名" } } }
}

fun normalizeServerUrl(raw: String): String {
    val trimmed = raw.trim().trimEnd('/')
    if (trimmed.isEmpty()) return ""
    return if (trimmed.startsWith("http://", ignoreCase = true) || trimmed.startsWith("https://", ignoreCase = true)) {
        trimmed
    } else {
        "http://$trimmed"
    }
}
