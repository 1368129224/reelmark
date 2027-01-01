import Foundation

final class ReelmarkRepository {
    private var token: String
    private var client: ReelmarkClient

    init(serverUrl: String, initialToken: String = "") {
        self.token = initialToken
        self.client = ReelmarkClient(baseUrl: serverUrl, tokenProvider: { "" })
        self.client = ReelmarkClient(baseUrl: serverUrl, tokenProvider: { [weak self] in self?.token ?? "" })
    }

    var serverUrl: String {
        client.normalizedBaseUrl
    }

    func updateSession(serverUrl: String, newToken: String) {
        token = newToken
        client = ReelmarkClient(baseUrl: serverUrl, tokenProvider: { [weak self] in self?.token ?? "" })
    }

    func streamUrl(mediaId: Int64) -> URL? {
        client.streamUrl(mediaId: mediaId)
    }

    func hlsUrl(mediaId: Int64, profile: String) -> URL? {
        client.hlsUrl(mediaId: mediaId, profile: profile)
    }

    func stopHls(mediaId: Int64, profile: String) async {
        let _: SimpleOkResponse? = try? await client.request(
            method: "DELETE",
            path: "api/v1/media/\(mediaId)/hls/\(profile)"
        )
    }

    func streamHeaders() -> [String: String] {
        client.authHeaders()
    }

    func formatError(_ error: Error) -> String {
        client.formatError(error)
    }

    func testConnection(targetUrl: String) async throws -> ServerInfo {
        let probe = ReelmarkClient(baseUrl: targetUrl, tokenProvider: { "" })
        return try await probe.request(method: "GET", path: "api/v1/info")
    }

    func login(targetUrl: String, username: String, password: String) async throws -> TokenResponse {
        let loginClient = ReelmarkClient(baseUrl: targetUrl, tokenProvider: { "" })
        let res: TokenResponse = try await loginClient.request(
            method: "POST",
            path: "api/v1/auth/login",
            body: LoginRequest(username: username, password: password, ttlDays: 30)
        )
        updateSession(serverUrl: targetUrl, newToken: res.token)
        return res
    }

    func verifySession() async throws -> MeResponse {
        try await client.request(method: "GET", path: "api/v1/auth/me")
    }

    func refreshToken(ttlDays: Int = 30) async throws -> TokenResponse {
        let res: TokenResponse = try await client.request(
            method: "POST",
            path: "api/v1/auth/refresh",
            body: RefreshRequest(ttlDays: ttlDays)
        )
        if !res.token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            updateSession(serverUrl: serverUrl, newToken: res.token)
        }
        return res
    }

    func listSources() async throws -> [SourceStat] {
        try await client.request(method: "GET", path: "api/v1/sources")
    }

    func listTargets() async throws -> [TargetInfo] {
        try await client.request(method: "GET", path: "api/v1/targets")
    }

    func browse(
        sourceId: String,
        path: String = "",
        query: String = "",
        filter: String = "",
        sort: String = "name",
        order: String = "asc",
        page: Int = 1,
        pageSize: Int = 300
    ) async throws -> BrowseResponse {
        try await client.request(
            method: "GET",
            path: "api/v1/browse",
            queryItems: [
                URLQueryItem(name: "source", value: sourceId),
                URLQueryItem(name: "path", value: path),
                URLQueryItem(name: "q", value: query),
                URLQueryItem(name: "filter", value: filter),
                URLQueryItem(name: "sort", value: sort),
                URLQueryItem(name: "dir", value: order),
                URLQueryItem(name: "page", value: String(page)),
                URLQueryItem(name: "page_size", value: String(pageSize)),
            ]
        )
    }

    /// Persists star rating. When rating 1..5 stars, ensures per-file organize metadata (tag + title)
    /// is persisted without overwriting custom values and marks the file as watched.
    func rateMedia(item: MediaItem, stars: Int) async throws -> MediaItem {
        let clamped = min(max(stars, 0), 5)
        let _: RatingResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/\(item.id)/rating",
            body: RatingRequest(stars: clamped)
        )
        if clamped == 0 {
            var copy = item
            copy.rating = 0
            return copy
        }

        let tag = item.orgTag.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? deriveDefaultTag(item.relPath)
            : item.orgTag
        let trimmedTitle = item.title.trimmingCharacters(in: .whitespacesAndNewlines)
        let title = (!trimmedTitle.isEmpty && trimmedTitle != "未命名") ? item.title : deriveDefaultTitle(item.name)

        let metaRes: OrgMetaResponse? = try? await client.request(
            method: "POST",
            path: "api/v1/media/\(item.id)/org-meta",
            body: OrgMetaRequest(tag: tag, name: title)
        )

        var watched = item.watched
        if !watched {
            let wRes: WatchedResponse? = try? await client.request(
                method: "POST",
                path: "api/v1/media/\(item.id)/watched",
                body: WatchedRequest(watched: true)
            )
            if wRes?.ok == true {
                watched = true
            }
        }

        var updated = item
        updated.rating = clamped
        if let mTag = metaRes?.orgTag, !mTag.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            updated.orgTag = mTag
        } else {
            updated.orgTag = tag
        }
        if let mTitle = metaRes?.title, !mTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            updated.title = mTitle
        } else {
            updated.title = title
        }
        updated.watched = watched
        return updated
    }

    func updateOrgMeta(item: MediaItem, tag: String, title: String) async throws -> MediaItem {
        let res: OrgMetaResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/\(item.id)/org-meta",
            body: OrgMetaRequest(
                tag: tag.trimmingCharacters(in: .whitespacesAndNewlines),
                name: title.trimmingCharacters(in: .whitespacesAndNewlines)
            )
        )
        var watched = item.watched
        if !watched {
            let wRes: WatchedResponse? = try? await client.request(
                method: "POST",
                path: "api/v1/media/\(item.id)/watched",
                body: WatchedRequest(watched: true)
            )
            if wRes?.ok == true {
                watched = true
            }
        }
        var updated = item
        updated.orgTag = res.orgTag
        updated.title = res.title
        updated.watched = watched
        return updated
    }

    func toggleWatched(item: MediaItem, watched: Bool) async throws -> MediaItem {
        let _: WatchedResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/\(item.id)/watched",
            body: WatchedRequest(watched: watched)
        )
        var updated = item
        updated.watched = watched
        if !watched {
            updated.position = 0.0
        }
        return updated
    }

    func deleteMedia(mediaId: Int64) async throws {
        let _: SimpleOkResponse = try await client.request(
            method: "DELETE",
            path: "api/v1/media/\(mediaId)",
            queryItems: [URLQueryItem(name: "confirm", value: "1")]
        )
    }

    func reportProgress(
        mediaId: Int64,
        positionSec: Double,
        durationSec: Double,
        ended: Bool = false,
        playing: Bool = false
    ) async throws -> Bool {
        let res: ProgressResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/\(mediaId)/progress",
            body: ProgressRequest(
                position: max(0.0, positionSec),
                duration: max(0.0, durationSec),
                ended: ended,
                playing: playing
            )
        )
        return res.watched
    }

    func reportDuration(mediaId: Int64, durationSec: Double, width: Int, height: Int) async {
        if durationSec <= 0 && width <= 0 && height <= 0 { return }
        let _: SimpleOkResponse? = try? await client.request(
            method: "POST",
            path: "api/v1/media/\(mediaId)/duration",
            body: DurationRequest(
                duration: max(0.0, durationSec),
                width: max(0, width),
                height: max(0, height)
            )
        )
    }

    func batchSetWatched(ids: [Int64], watched: Bool) async throws -> Int {
        let res: BatchMediaResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/batch",
            body: BatchMediaRequest(ids: ids, action: "watched", watched: watched)
        )
        return res.updated
    }

    func batchRate(ids: [Int64], stars: Int) async throws -> Int {
        let clamped = min(max(stars, 0), 5)
        let res: BatchMediaResponse = try await client.request(
            method: "POST",
            path: "api/v1/media/batch",
            body: BatchMediaRequest(ids: ids, action: "rate", stars: clamped)
        )
        if (1 ... 5).contains(clamped) {
            let _: BatchMediaResponse? = try? await client.request(
                method: "POST",
                path: "api/v1/media/batch",
                body: BatchMediaRequest(ids: ids, action: "watched", watched: true)
            )
        }
        return res.updated
    }

    func runOrganize(targetId: String, ids: [Int64]) async throws -> Int64 {
        let res: OrganizeRunResponse = try await client.request(
            method: "POST",
            path: "api/v1/organize/run",
            body: OrganizeRunRequest(targetId: targetId, ids: ids, confirm: true)
        )
        return res.batchId
    }

    func getOrganizeBatch(batchId: Int64) async throws -> OrganizeBatch {
        let res: BatchDetailResponse = try await client.request(
            method: "GET",
            path: "api/v1/organize/batches/\(batchId)"
        )
        return res.batch
    }

    func getSettings() async throws -> SettingsResponse {
        try await client.request(method: "GET", path: "api/v1/settings")
    }

    func updateSettings(organize: OrganizeConfigDto, playback: PlaybackConfigDto) async throws -> SettingsUpdateResponse {
        try await client.request(
            method: "PUT",
            path: "api/v1/settings",
            body: SettingsUpdateRequest(organize: organize, playback: playback)
        )
    }

    func updateSources(_ sources: [SourceConfigDto]) async throws -> SettingsUpdateResponse {
        try await client.request(
            method: "PUT",
            path: "api/v1/settings",
            body: SettingsUpdateRequest(sources: sources)
        )
    }

    func updateTargets(_ targets: [TargetConfigDto]) async throws -> SettingsUpdateResponse {
        try await client.request(
            method: "PUT",
            path: "api/v1/settings",
            body: SettingsUpdateRequest(targets: targets)
        )
    }

    func browseDirs(root: String, sub: String = "") async throws -> DirBrowseResponse {
        try await client.request(
            method: "POST",
            path: "api/v1/dirs/browse",
            body: DirBrowseRequest(root: root, sub: sub)
        )
    }

    func mkdirDir(root: String, name: String, sub: String = "") async throws -> DirMkdirResponse {
        try await client.request(
            method: "POST",
            path: "api/v1/dirs/mkdir",
            body: DirMkdirRequest(root: root, sub: sub, name: name)
        )
    }

    func testPaths(sources: [SourceConfigDto], targets: [TargetConfigDto]) async throws -> [PathTestResult] {
        let res: TestPathsResponse = try await client.request(
            method: "POST",
            path: "api/v1/settings/test-paths",
            body: TestPathsRequest(sources: sources, targets: targets)
        )
        return res.results
    }

    func triggerScan(sourceId: String = "") async throws -> Int64 {
        let res: ScanResponse = try await client.request(
            method: "POST",
            path: "api/v1/scan",
            body: ScanRequest(source: sourceId)
        )
        return res.scanId
    }
}
