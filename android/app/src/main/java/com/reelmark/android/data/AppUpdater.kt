package com.reelmark.android.data

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.core.content.FileProvider
import com.google.gson.Gson
import com.reelmark.android.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

data class UpdateManifest(
    val versionCode: Int = 0,
    val versionName: String = "",
    val downloadUrl: String = "",
    val sha256: String = "",
    val notes: String = "",
)

enum class InstallLaunchResult {
    LAUNCHED,
    NEED_PERMISSION,
}

object AppUpdater {
    private val gson = Gson()

    private val httpClient: OkHttpClient =
        OkHttpClient
            .Builder()
            .followRedirects(true)
            .followSslRedirects(true)
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(120, TimeUnit.SECONDS)
            .build()

    suspend fun checkUpdate(manifestUrl: String = BuildConfig.UPDATE_MANIFEST_URL): UpdateManifest? =
        withContext(Dispatchers.IO) {
            val req =
                Request
                    .Builder()
                    .url(manifestUrl)
                    .header("Cache-Control", "no-cache")
                    .header("Accept", "application/json")
                    .build()
            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    error("检查更新失败 (HTTP ${resp.code})")
                }
                val body = resp.body?.string().orEmpty()
                if (body.isBlank()) {
                    error("版本清单为空")
                }
                val manifest = gson.fromJson(body, UpdateManifest::class.java)
                if (manifest == null || manifest.versionCode <= 0 || manifest.downloadUrl.isBlank()) {
                    error("版本清单格式无效")
                }
                if (manifest.versionCode > BuildConfig.VERSION_CODE) {
                    manifest
                } else {
                    null
                }
            }
        }

    suspend fun downloadApk(
        context: Context,
        manifest: UpdateManifest,
        onProgress: (Float) -> Unit,
    ): File =
        withContext(Dispatchers.IO) {
            val updatesDir = File(context.cacheDir, "updates").apply { mkdirs() }
            val targetFile = File(updatesDir, "Reelmark-update.apk")
            val partFile = File(updatesDir, "Reelmark-update.apk.part")
            partFile.delete()

            val req =
                Request
                    .Builder()
                    .url(manifest.downloadUrl)
                    .header("Cache-Control", "no-cache")
                    .build()

            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    error("下载安装包失败 (HTTP ${resp.code})")
                }
                val body = resp.body ?: error("安装包响应为空")
                val totalBytes = body.contentLength()
                val digest = MessageDigest.getInstance("SHA-256")

                body.byteStream().use { input ->
                    FileOutputStream(partFile).use { output ->
                        val buffer = ByteArray(16 * 1024)
                        var downloaded = 0L
                        var lastReported = -1
                        while (true) {
                            val read = input.read(buffer)
                            if (read < 0) break
                            output.write(buffer, 0, read)
                            digest.update(buffer, 0, read)
                            downloaded += read
                            if (totalBytes > 0L) {
                                val pct = ((downloaded * 100L) / totalBytes).toInt().coerceIn(0, 100)
                                if (pct != lastReported) {
                                    lastReported = pct
                                    onProgress(pct / 100f)
                                }
                            }
                        }
                        output.flush()
                    }
                }

                if (manifest.sha256.isNotBlank()) {
                    val actual = digest.digest().joinToString("") { "%02x".format(it) }
                    if (!actual.equals(manifest.sha256.trim(), ignoreCase = true)) {
                        partFile.delete()
                        error("安装包校验失败（SHA-256 不匹配）")
                    }
                }
            }

            if (targetFile.exists()) {
                targetFile.delete()
            }
            if (!partFile.renameTo(targetFile)) {
                partFile.copyTo(targetFile, overwrite = true)
                partFile.delete()
            }
            onProgress(1f)
            targetFile
        }

    fun installApk(
        context: Context,
        apkFile: File,
    ): InstallLaunchResult {
        if (!context.packageManager.canRequestPackageInstalls()) {
            val intent =
                Intent(
                    Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:${context.packageName}"),
                ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(intent)
            return InstallLaunchResult.NEED_PERMISSION
        }

        val uri =
            FileProvider.getUriForFile(
                context,
                "${context.packageName}.fileprovider",
                apkFile,
            )
        val intent =
            Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
        return InstallLaunchResult.LAUNCHED
    }
}
