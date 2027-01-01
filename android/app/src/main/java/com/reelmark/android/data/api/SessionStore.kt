package com.reelmark.android.data.api

import android.content.Context
import android.content.SharedPreferences

data class SavedSession(
    val serverUrl: String = DEFAULT_SERVER_URL,
    val username: String = "admin",
    val token: String = "",
    val expiresAt: Long = 0L,
    val lastSourceId: String = "",
    val autoAdvanceOnRate: Boolean = false,
    val transcodeEnabled: Boolean = false,
    val streamQuality: String = "orig",
    val lastTranscodeProfile: String = "720p",
) {
    val isLoggedIn: Boolean
        get() = serverUrl.isNotBlank() && token.isNotBlank()

    companion object {
        const val DEFAULT_SERVER_URL = "http://192.168.1.100:58097"
    }
}

class SessionStore(
    context: Context,
) {
    private val prefs: SharedPreferences =
        context.getSharedPreferences("reelmark_session", Context.MODE_PRIVATE)

    fun load(): SavedSession {
        val enabled = prefs.getBoolean(KEY_TRANSCODE_ENABLED, false)
        val rawQuality = prefs.getString(KEY_STREAM_QUALITY, "orig") ?: "orig"
        val lastProfile = prefs.getString(KEY_LAST_TRANSCODE_PROFILE, "720p") ?: "720p"
        val safeLast = if (lastProfile == "1080p" || lastProfile == "720p" || lastProfile == "540p") lastProfile else "720p"
        val safeQuality =
            when {
                !enabled -> "orig"
                rawQuality == "1080p" || rawQuality == "720p" || rawQuality == "540p" -> rawQuality
                else -> safeLast
            }
        return SavedSession(
            serverUrl = prefs.getString(KEY_SERVER_URL, SavedSession.DEFAULT_SERVER_URL) ?: SavedSession.DEFAULT_SERVER_URL,
            username = prefs.getString(KEY_USERNAME, "admin") ?: "admin",
            token = prefs.getString(KEY_TOKEN, "") ?: "",
            expiresAt = prefs.getLong(KEY_EXPIRES_AT, 0L),
            lastSourceId = prefs.getString(KEY_LAST_SOURCE, "") ?: "",
            autoAdvanceOnRate = prefs.getBoolean(KEY_AUTO_ADVANCE, false),
            transcodeEnabled = enabled,
            streamQuality = safeQuality,
            lastTranscodeProfile = safeLast,
        )
    }

    fun saveLogin(
        serverUrl: String,
        username: String,
        token: String,
        expiresAt: Long,
    ) {
        prefs
            .edit()
            .putString(KEY_SERVER_URL, serverUrl)
            .putString(KEY_USERNAME, username)
            .putString(KEY_TOKEN, token)
            .putLong(KEY_EXPIRES_AT, expiresAt)
            .apply()
    }

    fun saveLastSource(sourceId: String) {
        prefs.edit().putString(KEY_LAST_SOURCE, sourceId).apply()
    }

    fun saveAutoAdvanceOnRate(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_AUTO_ADVANCE, enabled).apply()
    }

    fun saveTranscodePreference(
        enabled: Boolean,
        quality: String,
        lastProfile: String,
    ) {
        prefs
            .edit()
            .putBoolean(KEY_TRANSCODE_ENABLED, enabled)
            .putString(KEY_STREAM_QUALITY, quality)
            .putString(KEY_LAST_TRANSCODE_PROFILE, lastProfile)
            .apply()
    }

    fun clearToken() {
        prefs
            .edit()
            .remove(KEY_TOKEN)
            .remove(KEY_EXPIRES_AT)
            .apply()
    }

    private companion object {
        const val KEY_SERVER_URL = "server_url"
        const val KEY_USERNAME = "username"
        const val KEY_TOKEN = "token"
        const val KEY_EXPIRES_AT = "expires_at"
        const val KEY_LAST_SOURCE = "last_source_id"
        const val KEY_AUTO_ADVANCE = "auto_advance_on_rate"
        const val KEY_TRANSCODE_ENABLED = "transcode_enabled"
        const val KEY_STREAM_QUALITY = "stream_quality"
        const val KEY_LAST_TRANSCODE_PROFILE = "last_transcode_profile"
    }
}
