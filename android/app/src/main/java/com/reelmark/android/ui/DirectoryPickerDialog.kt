package com.reelmark.android.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelMuted
import com.reelmark.android.ui.theme.ReelStar
import com.reelmark.android.ui.theme.ReelSurfaceVariant
import kotlinx.coroutines.launch

private fun parentAbsDir(path: String): String {
    val clean = path.trim().trimEnd('/')
    if (clean.isEmpty() || clean == "/") return ""
    val idx = clean.lastIndexOf('/')
    return if (idx <= 0) "/" else clean.substring(0, idx)
}

@Composable
fun DirectoryPickerDialog(
    title: String,
    initialPath: String,
    onBrowse: suspend (String) -> Result<DirBrowseResponse>,
    onMkdir: suspend (String, String) -> Result<DirMkdirResponse>,
    onChoose: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var currentPath by remember(initialPath) {
        mutableStateOf(initialPath.trim().ifBlank { "/media" })
    }
    var listing by remember { mutableStateOf<DirBrowseResponse?>(null) }
    var loading by remember { mutableStateOf(true) }
    var errorMsg by remember { mutableStateOf("") }
    var newFolderName by remember { mutableStateOf("") }
    var creating by remember { mutableStateOf(false) }

    fun loadPath(target: String) {
        val clean = target.trim().ifBlank { "/media" }
        currentPath = clean
        loading = true
        errorMsg = ""
        scope.launch {
            onBrowse(clean)
                .onSuccess { res ->
                    listing = res
                    currentPath = res.absPath.ifBlank { clean }
                    loading = false
                }.onFailure { err ->
                    listing = null
                    loading = false
                    errorMsg = err.message ?: "读取目录失败"
                }
        }
    }

    LaunchedEffect(initialPath) {
        loadPath(initialPath.trim().ifBlank { "/media" })
    }

    val parent = parentAbsDir(currentPath)

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                // Current container & host path + quick parent button
                Surface(
                    color = ReelSurfaceVariant,
                    shape = RoundedCornerShape(10.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        Text(
                            text = currentPath,
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                        )
                        val host = listing?.hostPath.orEmpty()
                        if (host.isNotBlank()) {
                            Text(
                                text = "宿主机：$host",
                                style = MaterialTheme.typography.labelSmall,
                                color = ReelMuted,
                            )
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedButton(
                        onClick = { if (parent.isNotBlank()) loadPath(parent) },
                        enabled = parent.isNotBlank() && !loading,
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("上一级")
                    }
                    OutlinedButton(
                        onClick = { loadPath("/media") },
                        enabled = currentPath != "/media" && !loading,
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                    ) {
                        Text("/media")
                    }
                }

                // Inline create new folder
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = newFolderName,
                        onValueChange = { newFolderName = it },
                        placeholder = { Text("新建文件夹名") },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    Button(
                        onClick = {
                            val name = newFolderName.trim()
                            if (name.isEmpty()) return@Button
                            creating = true
                            errorMsg = ""
                            scope.launch {
                                onMkdir(currentPath, name)
                                    .onSuccess { res ->
                                        creating = false
                                        newFolderName = ""
                                        onChoose(res.absPath.ifBlank { "$currentPath/$name" })
                                    }.onFailure { err ->
                                        creating = false
                                        errorMsg = err.message ?: "新建目录失败"
                                    }
                            }
                        },
                        enabled = newFolderName.trim().isNotEmpty() && !creating,
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                    ) {
                        Icon(Icons.Filled.CreateNewFolder, contentDescription = "新建", modifier = Modifier.size(18.dp))
                    }
                }

                if (errorMsg.isNotBlank()) {
                    Text(errorMsg, color = ReelDanger, style = MaterialTheme.typography.labelSmall)
                }

                HorizontalDivider(color = ReelSurfaceVariant)

                // Subdirectory list
                Box(
                    modifier =
                        Modifier
                            .fillMaxWidth()
                            .heightIn(min = 120.dp, max = 260.dp),
                ) {
                    when {
                        loading -> {
                            CircularProgressIndicator(modifier = Modifier.align(Alignment.Center).size(26.dp))
                        }

                        listing == null -> {
                            Text(
                                text = "无法打开此目录，可点上方「上一级」或「/media」重新选择。",
                                color = ReelMuted,
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.align(Alignment.Center),
                            )
                        }

                        listing!!.dirs.isEmpty() -> {
                            Text(
                                text = "当前目录下没有子文件夹，可直接选定当前目录或在上方新建。",
                                color = ReelMuted,
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.align(Alignment.Center),
                            )
                        }

                        else -> {
                            LazyColumn(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                items(listing!!.dirs, key = { it.absPath }) { dir ->
                                    Surface(
                                        color = ReelSurfaceVariant.copy(alpha = 0.6f),
                                        shape = RoundedCornerShape(10.dp),
                                        modifier =
                                            Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(10.dp))
                                                .clickable { loadPath(dir.absPath) },
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(start = 10.dp, end = 6.dp, top = 8.dp, bottom = 8.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                                        ) {
                                            Icon(
                                                imageVector = Icons.Filled.Folder,
                                                contentDescription = null,
                                                tint = ReelStar,
                                                modifier = Modifier.size(20.dp),
                                            )
                                            Text(
                                                text = dir.name,
                                                style = MaterialTheme.typography.bodyMedium,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f),
                                            )
                                            TextButton(
                                                onClick = { onChoose(dir.absPath) },
                                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                            ) {
                                                Text("选中")
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onChoose(currentPath) },
                enabled = !loading && currentPath.isNotBlank(),
            ) {
                Text("选定当前目录")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}
