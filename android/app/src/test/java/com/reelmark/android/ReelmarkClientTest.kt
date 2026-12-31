package com.reelmark.android

import com.reelmark.android.data.ReelmarkRepository
import com.reelmark.android.data.model.MediaItem
import com.reelmark.android.data.model.OrganizeConfigDto
import com.reelmark.android.data.model.PlaybackConfigDto
import com.reelmark.android.data.model.SourceConfigDto
import com.reelmark.android.data.model.TargetConfigDto
import com.reelmark.android.data.model.deriveDefaultTag
import com.reelmark.android.data.model.deriveDefaultTitle
import com.reelmark.android.data.model.normalizeServerUrl
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class ReelmarkClientTest {
    private lateinit var server: MockWebServer

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun helperDerivationsMatchBackendConventions() {
        assertEquals("http://192.168.1.100:58097", normalizeServerUrl("192.168.1.100:58097/"))
        assertEquals("https://rm.zooter.eu.org", normalizeServerUrl("https://rm.zooter.eu.org///"))
        assertEquals("走光", deriveDefaultTag("tags/走光/clip.mp4"))
        assertEquals("未分类", deriveDefaultTag("clip.mp4"))
        assertEquals("演示标题", deriveDefaultTitle("-1002265462358_11759_演示标题 (2).mp4"))
        assertEquals("(85)", deriveDefaultTitle("(85).mp4"))

        val item =
            MediaItem(
                id = 1L,
                relPath = "tags/走光/clip.mp4",
                name = "clip.mp4",
                title = "新娘伴娘",
                orgTag = "走光",
                ext = ".mp4",
                rating = 4,
            )
        assertEquals("4星-走光-新娘伴娘.mp4", item.organizedFileName)
        assertEquals("0星-走光-新娘伴娘.mp4", item.copy(rating = 0).organizedFileName)
    }

    @Test
    fun batchWatchedAndOrganizeUseV1Endpoints() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"updated":2}"""))
            server.enqueue(MockResponse().setResponseCode(202).setBody("""{"batch_id":9}"""))
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"batch":{"id":9,"target_id":"lib","mode":"move","ok_count":2,"fail_count":0,"status":"done"}}"""),
            )

            val repo = ReelmarkRepository(base, "tok-batch")
            assertEquals(2, repo.batchSetWatched(listOf(10L, 11L), true))
            val batchId = repo.runOrganize("lib", listOf(10L, 11L))
            assertEquals(9L, batchId)
            val detail = repo.getOrganizeBatch(batchId)
            assertEquals("done", detail.status)
            assertEquals(2, detail.okCount)

            val r1 = server.takeRequest()
            assertEquals("/api/v1/media/batch", r1.path)
            assertEquals("Bearer tok-batch", r1.getHeader("Authorization"))
            val r2 = server.takeRequest()
            assertEquals("/api/v1/organize/run", r2.path)
            val r3 = server.takeRequest()
            assertEquals("/api/v1/organize/batches/9", r3.path)
        }

    @Test
    fun loginInjectsBearerAndRateStampsMetadata() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"ok":true,"username":"admin","token":"tok-abc","token_type":"Bearer","expires_at":1900000000}"""),
            )
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"stars":5}"""))
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"ok":true,"org_tag":"走光","org_stars":0,"title":"演示标题"}"""),
            )
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"watched":true}"""))

            val repo = ReelmarkRepository(base)
            val tokenRes = repo.login(base, "admin", "password123")
            assertEquals("tok-abc", tokenRes.token)

            val item =
                MediaItem(
                    id = 42L,
                    sourceId = "main",
                    relPath = "tags/走光/-1002265462358_11759_演示标题 (1).mp4",
                    name = "-1002265462358_11759_演示标题 (1).mp4",
                    watched = false,
                    rating = 0,
                )
            val updated = repo.rateMedia(item, 5)
            assertEquals(5, updated.rating)
            assertEquals("走光", updated.orgTag)
            assertEquals("演示标题", updated.title)
            assertTrue(updated.watched)

            val loginReq = server.takeRequest()
            assertEquals("/api/v1/auth/login", loginReq.path)

            val rateReq = server.takeRequest()
            assertEquals("/api/v1/media/42/rating", rateReq.path)
            assertEquals("Bearer tok-abc", rateReq.getHeader("Authorization"))

            val metaReq = server.takeRequest()
            assertEquals("/api/v1/media/42/org-meta", metaReq.path)
            assertEquals("Bearer tok-abc", metaReq.getHeader("Authorization"))

            val watchedReq = server.takeRequest()
            assertEquals("/api/v1/media/42/watched", watchedReq.path)
            assertEquals("Bearer tok-abc", watchedReq.getHeader("Authorization"))
        }

    @Test
    fun clearingRatingToZeroDoesNotStampWatched() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"stars":0}"""))

            val repo = ReelmarkRepository(base, "tok-xyz")
            val item = MediaItem(id = 7L, name = "a.mp4", relPath = "a.mp4", rating = 4, watched = false)
            val updated = repo.rateMedia(item, 0)
            assertEquals(0, updated.rating)
            assertFalse(updated.watched)
            assertEquals(1, server.requestCount)
        }

    @Test
    fun deleteMediaSendsConfirmedDeleteRequest() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true}"""))

            val repo = ReelmarkRepository(base, "tok-del")
            repo.deleteMedia(99L)

            val req = server.takeRequest()
            assertEquals("DELETE", req.method)
            assertEquals("/api/v1/media/99?confirm=1", req.path)
            assertEquals("Bearer tok-del", req.getHeader("Authorization"))
        }

    @Test
    fun settingsReadUpdateAndScanUseV1Endpoints() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody(
                        """{"config":{"sources":[{"id":"main","name":"主库","path":"/media/source1","enabled":true}],"targets":[{"id":"lib","name":"整理库","path":"/media/target1","mode":"move","subdir_template":"{{ .Tag }}"}],"organize":{"default_target":"lib","require_watched":true,"keep_organized_in_list":true},"playback":{"watched_threshold":0.9,"save_progress":true,"reset_progress_on_unwatch":true}},"host_paths":{}}""",
                    ),
            )
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"reloaded":true}"""))
            server.enqueue(MockResponse().setResponseCode(202).setBody("""{"scan_id":3}"""))

            val repo = ReelmarkRepository(base, "tok-set")
            val settings = repo.getSettings()
            assertEquals("lib", settings.config.organize.defaultTarget)
            assertEquals(1, settings.config.sources.size)

            repo.updateSettings(
                OrganizeConfigDto(defaultTarget = "lib", requireWatched = false),
                PlaybackConfigDto(watchedThreshold = 0.8),
            )
            assertEquals(3L, repo.triggerScan(""))

            assertEquals("/api/v1/settings", server.takeRequest().path)
            val putReq = server.takeRequest()
            assertEquals("PUT", putReq.method)
            assertEquals("/api/v1/settings", putReq.path)
            val scanReq = server.takeRequest()
            assertEquals("POST", scanReq.method)
            assertEquals("/api/v1/scan", scanReq.path)
        }

    @Test
    fun dirBrowseMkdirAndSourceTargetUpdatesWork() =
        runTest {
            val base = server.url("").toString().trimEnd('/')
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody(
                        """{"root":"/media","path":"","abs_path":"/media","parent":"","host_path":"","dirs":[{"name":"source2","path":"source2","abs_path":"/media/source2","host_path":"/mnt/zero/nsfw/download"}]}""",
                    ),
            )
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"ok":true,"path":"newdir","abs_path":"/media/target1/newdir","host_path":""}"""),
            )
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"reloaded":true,"scan_triggered":true}"""))
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"ok":true,"reloaded":true,"scan_triggered":false}"""))

            val repo = ReelmarkRepository(base, "tok-dir")
            val dirs = repo.browseDirs("/media")
            assertEquals(1, dirs.dirs.size)
            assertEquals("/media/source2", dirs.dirs.first().absPath)

            val created = repo.mkdirDir("/media/target1", "newdir")
            assertEquals("/media/target1/newdir", created.absPath)

            val srcRes = repo.updateSources(listOf(SourceConfigDto(id = "s1", name = "下载", path = "/media/source2")))
            assertTrue(srcRes.scanTriggered)

            val tgtRes =
                repo.updateTargets(
                    listOf(TargetConfigDto(id = "t1", name = "整理", path = "/media/target1", subdirTemplate = "{{ .Tag }}")),
                )
            assertTrue(tgtRes.ok)

            assertEquals("/api/v1/dirs/browse", server.takeRequest().path)
            assertEquals("/api/v1/dirs/mkdir", server.takeRequest().path)
            assertEquals("/api/v1/settings", server.takeRequest().path)
            assertEquals("/api/v1/settings", server.takeRequest().path)
        }
}
