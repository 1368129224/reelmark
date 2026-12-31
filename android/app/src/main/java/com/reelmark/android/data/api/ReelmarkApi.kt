package com.reelmark.android.data.api

import com.reelmark.android.data.model.BatchDetailResponse
import com.reelmark.android.data.model.BatchMediaRequest
import com.reelmark.android.data.model.BatchMediaResponse
import com.reelmark.android.data.model.BrowseResponse
import com.reelmark.android.data.model.DirBrowseRequest
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirRequest
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.data.model.DurationRequest
import com.reelmark.android.data.model.LoginRequest
import com.reelmark.android.data.model.MeResponse
import com.reelmark.android.data.model.OrgMetaRequest
import com.reelmark.android.data.model.OrgMetaResponse
import com.reelmark.android.data.model.OrganizeRunRequest
import com.reelmark.android.data.model.OrganizeRunResponse
import com.reelmark.android.data.model.ProgressRequest
import com.reelmark.android.data.model.ProgressResponse
import com.reelmark.android.data.model.RatingRequest
import com.reelmark.android.data.model.RatingResponse
import com.reelmark.android.data.model.RefreshRequest
import com.reelmark.android.data.model.ScanRequest
import com.reelmark.android.data.model.ScanResponse
import com.reelmark.android.data.model.ServerInfo
import com.reelmark.android.data.model.SettingsResponse
import com.reelmark.android.data.model.SettingsUpdateRequest
import com.reelmark.android.data.model.SettingsUpdateResponse
import com.reelmark.android.data.model.SimpleOkResponse
import com.reelmark.android.data.model.SourceStat
import com.reelmark.android.data.model.TargetInfo
import com.reelmark.android.data.model.TestPathsRequest
import com.reelmark.android.data.model.TestPathsResponse
import com.reelmark.android.data.model.TokenResponse
import com.reelmark.android.data.model.WatchedRequest
import com.reelmark.android.data.model.WatchedResponse
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query

interface ReelmarkApi {
    @GET("api/v1/info")
    suspend fun info(): ServerInfo

    @POST("api/v1/auth/login")
    suspend fun login(
        @Body body: LoginRequest,
    ): TokenResponse

    @POST("api/v1/auth/refresh")
    suspend fun refresh(
        @Body body: RefreshRequest = RefreshRequest(),
    ): TokenResponse

    @GET("api/v1/auth/me")
    suspend fun me(): MeResponse

    @GET("api/v1/sources")
    suspend fun sources(): List<SourceStat>

    @GET("api/v1/browse")
    suspend fun browse(
        @Query("source") source: String,
        @Query("path") path: String = "",
        @Query("q") q: String = "",
        @Query("filter") filter: String = "",
        @Query("sort") sort: String = "name",
        @Query("dir") dir: String = "asc",
        @Query("page") page: Int = 1,
        @Query("page_size") pageSize: Int = 200,
    ): BrowseResponse

    @POST("api/v1/media/{id}/rating")
    suspend fun rate(
        @Path("id") id: Long,
        @Body body: RatingRequest,
    ): RatingResponse

    @POST("api/v1/media/{id}/org-meta")
    suspend fun updateOrgMeta(
        @Path("id") id: Long,
        @Body body: OrgMetaRequest,
    ): OrgMetaResponse

    @POST("api/v1/media/{id}/watched")
    suspend fun setWatched(
        @Path("id") id: Long,
        @Body body: WatchedRequest,
    ): WatchedResponse

    @POST("api/v1/media/{id}/progress")
    suspend fun reportProgress(
        @Path("id") id: Long,
        @Body body: ProgressRequest,
    ): ProgressResponse

    @POST("api/v1/media/{id}/duration")
    suspend fun reportDuration(
        @Path("id") id: Long,
        @Body body: DurationRequest,
    ): SimpleOkResponse

    @DELETE("api/v1/media/{id}")
    suspend fun deleteMedia(
        @Path("id") id: Long,
        @Query("confirm") confirm: Int = 1,
    ): SimpleOkResponse

    @DELETE("api/v1/media/{id}/hls/{profile}")
    suspend fun stopHls(
        @Path("id") id: Long,
        @Path("profile") profile: String,
    ): SimpleOkResponse

    @POST("api/v1/media/batch")
    suspend fun batchMedia(
        @Body body: BatchMediaRequest,
    ): BatchMediaResponse

    @GET("api/v1/targets")
    suspend fun targets(): List<TargetInfo>

    @POST("api/v1/organize/run")
    suspend fun runOrganize(
        @Body body: OrganizeRunRequest,
    ): OrganizeRunResponse

    @GET("api/v1/organize/batches/{id}")
    suspend fun getOrganizeBatch(
        @Path("id") id: Long,
    ): BatchDetailResponse

    @GET("api/v1/settings")
    suspend fun getSettings(): SettingsResponse

    @PUT("api/v1/settings")
    suspend fun updateSettings(
        @Body body: SettingsUpdateRequest,
    ): SettingsUpdateResponse

    @POST("api/v1/scan")
    suspend fun triggerScan(
        @Body body: ScanRequest = ScanRequest(),
    ): ScanResponse

    @POST("api/v1/dirs/browse")
    suspend fun browseDirs(
        @Body body: DirBrowseRequest,
    ): DirBrowseResponse

    @POST("api/v1/dirs/mkdir")
    suspend fun mkdirDir(
        @Body body: DirMkdirRequest,
    ): DirMkdirResponse

    @POST("api/v1/settings/test-paths")
    suspend fun testPaths(
        @Body body: TestPathsRequest,
    ): TestPathsResponse
}
