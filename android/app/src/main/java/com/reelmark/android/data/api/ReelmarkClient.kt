package com.reelmark.android.data.api

import com.google.gson.Gson
import com.reelmark.android.data.model.ApiErrorBody
import com.reelmark.android.data.model.normalizeServerUrl
import okhttp3.OkHttpClient
import retrofit2.HttpException
import retrofit2.Retrofit
import retrofit2.converter.gson.GsonConverterFactory
import java.io.IOException
import java.util.concurrent.TimeUnit

class ReelmarkClient(
    baseUrl: String,
    @Volatile private var tokenProvider: () -> String,
) {
    val normalizedBaseUrl: String = normalizeServerUrl(baseUrl)
    private val gson = Gson()

    val okHttpClient: OkHttpClient =
        OkHttpClient
            .Builder()
            .connectTimeout(12, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            .retryOnConnectionFailure(true)
            .addInterceptor { chain ->
                val orig = chain.request()
                val reqBuilder =
                    orig
                        .newBuilder()
                        .header("Accept", "application/json")
                val tok = tokenProvider()
                if (tok.isNotBlank() && orig.header("Authorization") == null) {
                    reqBuilder.header("Authorization", "Bearer $tok")
                }
                val req = reqBuilder.build()
                val canRetry = req.method.equals("GET", ignoreCase = true) || req.method.equals("HEAD", ignoreCase = true)
                val maxRetries = if (canRetry) MAX_TIMEOUT_RETRIES else 0

                var lastErr: IOException? = null
                for (attempt in 0..maxRetries) {
                    try {
                        val resp = chain.proceed(req)
                        if (canRetry && (resp.code == 408 || resp.code == 502 || resp.code == 503 || resp.code == 504) &&
                            attempt < maxRetries
                        ) {
                            resp.close()
                            Thread.sleep(minOf(2000L, 200L * (attempt + 1)))
                            continue
                        }
                        return@addInterceptor resp
                    } catch (e: IOException) {
                        lastErr = e
                        if (attempt >= maxRetries) break
                        try {
                            Thread.sleep(minOf(2000L, 200L * (attempt + 1)))
                        } catch (_: InterruptedException) {
                            Thread.currentThread().interrupt()
                            break
                        }
                    }
                }
                throw lastErr ?: IOException("网络请求超时")
            }.build()

    val api: ReelmarkApi =
        Retrofit
            .Builder()
            .baseUrl("$normalizedBaseUrl/")
            .client(okHttpClient)
            .addConverterFactory(GsonConverterFactory.create(gson))
            .build()
            .create(ReelmarkApi::class.java)

    fun streamUrl(mediaId: Long): String = "$normalizedBaseUrl/api/v1/media/$mediaId/stream"

    fun hlsUrl(
        mediaId: Long,
        profile: String,
    ): String = "$normalizedBaseUrl/api/v1/media/$mediaId/hls/$profile/index.m3u8"

    fun parseError(throwable: Throwable): String {
        if (throwable is HttpException) {
            val raw = runCatching { throwable.response()?.errorBody()?.string() }.getOrNull()
            if (!raw.isNullOrBlank()) {
                val parsed = runCatching { gson.fromJson(raw, ApiErrorBody::class.java) }.getOrNull()
                if (!parsed?.error.isNullOrBlank()) {
                    return parsed?.error ?: "HTTP ${throwable.code()}"
                }
                val listMsg = parsed?.errors?.filter { it.isNotBlank() }?.joinToString("；")
                if (!listMsg.isNullOrBlank()) {
                    return listMsg
                }
            }
            return "HTTP ${throwable.code()}"
        }
        return throwable.message ?: "网络请求失败"
    }

    companion object {
        const val MAX_TIMEOUT_RETRIES = 3
    }
}
