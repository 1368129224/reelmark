package com.reelmark.android.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.reelmark.android.data.model.DirBrowseResponse
import com.reelmark.android.data.model.DirMkdirResponse
import com.reelmark.android.data.model.SourceConfigDto
import com.reelmark.android.data.model.TargetConfigDto
import com.reelmark.android.ui.theme.ReelAccent
import com.reelmark.android.ui.theme.ReelDanger
import com.reelmark.android.ui.theme.ReelMuted
import com.reelmark.android.ui.theme.ReelSurfaceVariant

private val CONFLICT_OPTIONS =
    listOf(
        "rename" to "重命名 (1)",
        "suffix" to "随机后缀",
        "skip" to "跳过",
        "overwrite" to "覆盖",
    )

private val SUBDIR_PRESETS =
    listOf(
        "按分类(推荐)" to "{{ .Tag }}",
        "日期/分类" to "{{ .Date }}/{{ .Tag }}",
        "平铺根目录" to "",
    )

@Composable
fun EditSourceDialog(
    initial: SourceConfigDto?,
    existingIds: Set<String>,
    onBrowseDirs: suspend (String) -> Result<DirBrowseResponse>,
    onMkdirDir: suspend (String, String) -> Result<DirMkdirResponse>,
    onSave: (originalId: String?, updated: SourceConfigDto) -> Unit,
    onDismiss: () -> Unit,
) {
    val isNew = initial == null
    val suggestedId =
        remember(existingIds) {
            var n = existingIds.size + 1
            while ("src$n" in existingIds) n++
            "src$n"
        }

    var id by remember(initial) { mutableStateOf(initial?.id ?: suggestedId) }
    var name by remember(initial) { mutableStateOf(initial?.name ?: "") }
    var path by remember(initial) { mutableStateOf(initial?.path ?: "/media") }
    var enabled by remember(initial) { mutableStateOf(initial?.enabled ?: true) }
    var excludeText by remember(initial) { mutableStateOf((initial?.exclude ?: listOf("@eaDir", ".*")).joinToString(", ")) }
    var err by remember { mutableStateOf("") }
    var pickerOpen by remember { mutableStateOf(false) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (isNew) "添加源路径" else "编辑源路径") },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedTextField(
                    value = name,
                    onValueChange = {
                        name = it
                        err = ""
                    },
                    label = { Text("显示名称") },
                    placeholder = { Text("如：新片库 / 走光目录") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                OutlinedTextField(
                    value = path,
                    onValueChange = {
                        path = it
                        err = ""
                    },
                    label = { Text("源目录路径（容器内）") },
                    placeholder = { Text("/media/source2") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                OutlinedButton(
                    onClick = { pickerOpen = true },
                    modifier = Modifier.fillMaxWidth(),
                    contentPadding = PaddingValues(vertical = 8.dp),
                ) {
                    Icon(Icons.Filled.FolderOpen, contentDescription = null, modifier = Modifier.size(18.dp))
                    Text("  浏览 / 新建目录", fontWeight = FontWeight.Medium)
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text("启用此源", style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = enabled, onCheckedChange = { enabled = it })
                }

                OutlinedTextField(
                    value = id,
                    onValueChange = {
                        id = it
                        err = ""
                    },
                    label = { Text("标识 ID（英文/数字）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                OutlinedTextField(
                    value = excludeText,
                    onValueChange = { excludeText = it },
                    label = { Text("排除规则（逗号分隔）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                if (err.isNotBlank()) {
                    Text(err, color = ReelDanger, style = MaterialTheme.typography.labelSmall)
                }
            }
        },
        confirmButton = {
            Button(
                onClick = {
                    val cleanId = id.trim()
                    val cleanPath = path.trim()
                    if (cleanId.isEmpty()) {
                        err = "标识 ID 不能为空"
                        return@Button
                    }
                    if (cleanPath.isEmpty()) {
                        err = "目录路径不能为空"
                        return@Button
                    }
                    val finalName =
                        name.trim().ifBlank {
                            cleanPath.trimEnd('/').substringAfterLast('/').ifBlank { cleanId }
                        }
                    val excludes = excludeText.split(',').map { it.trim() }.filter { it.isNotEmpty() }
                    onSave(
                        initial?.id,
                        SourceConfigDto(
                            id = cleanId,
                            name = finalName,
                            path = cleanPath,
                            enabled = enabled,
                            exclude = excludes,
                        ),
                    )
                },
            ) {
                Text("保存")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )

    if (pickerOpen) {
        DirectoryPickerDialog(
            title = "选择源目录",
            initialPath = path,
            onBrowse = onBrowseDirs,
            onMkdir = onMkdirDir,
            onChoose = { chosen ->
                path = chosen
                if (name.isBlank()) {
                    name = chosen.trimEnd('/').substringAfterLast('/')
                }
                pickerOpen = false
            },
            onDismiss = { pickerOpen = false },
        )
    }
}

@Composable
fun EditTargetDialog(
    initial: TargetConfigDto?,
    existingIds: Set<String>,
    onBrowseDirs: suspend (String) -> Result<DirBrowseResponse>,
    onMkdirDir: suspend (String, String) -> Result<DirMkdirResponse>,
    onSave: (originalId: String?, updated: TargetConfigDto) -> Unit,
    onDismiss: () -> Unit,
) {
    val isNew = initial == null
    val suggestedId =
        remember(existingIds) {
            var n = existingIds.size + 1
            while ("dst$n" in existingIds) n++
            "dst$n"
        }

    var id by remember(initial) { mutableStateOf(initial?.id ?: suggestedId) }
    var name by remember(initial) { mutableStateOf(initial?.name ?: "") }
    var path by remember(initial) { mutableStateOf(initial?.path ?: "/media/target1") }
    var mode by remember(initial) { mutableStateOf(initial?.mode ?: "move") }
    var onConflict by remember(initial) { mutableStateOf(initial?.onConflict ?: "rename") }
    var template by remember(initial) { mutableStateOf(initial?.template?.ifBlank { null } ?: "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}") }
    var subdirTemplate by remember(initial) { mutableStateOf(initial?.subdirTemplate ?: "{{ .Tag }}") }
    var err by remember { mutableStateOf("") }
    var pickerOpen by remember { mutableStateOf(false) }

    val previewSub =
        when (subdirTemplate.trim()) {
            "" -> ""
            "{{ .Tag }}" -> "走光/"
            "{{ .Date }}/{{ .Tag }}" -> "2026-12-27/走光/"
            else -> "${subdirTemplate.trim().trim('/')}/"
        }
    val previewPath = "${path.trim().trimEnd('/')}/${previewSub}4星-走光-示例.mp4"

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (isNew) "添加整理目标" else "编辑整理目标") },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedTextField(
                    value = name,
                    onValueChange = {
                        name = it
                        err = ""
                    },
                    label = { Text("目标名称") },
                    placeholder = { Text("如：整理库") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                OutlinedTextField(
                    value = path,
                    onValueChange = {
                        path = it
                        err = ""
                    },
                    label = { Text("目标根目录（只填库根）") },
                    placeholder = { Text("/media/target1") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                OutlinedButton(
                    onClick = { pickerOpen = true },
                    modifier = Modifier.fillMaxWidth(),
                    contentPadding = PaddingValues(vertical = 8.dp),
                ) {
                    Icon(Icons.Filled.FolderOpen, contentDescription = null, modifier = Modifier.size(18.dp))
                    Text("  浏览 / 新建目标目录", fontWeight = FontWeight.Medium)
                }

                // Mode chips: move / copy
                Text("整理方式", style = MaterialTheme.typography.labelMedium, color = ReelMuted)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = mode == "move",
                        onClick = { mode = "move" },
                        label = { Text("移动（移走源文件）") },
                    )
                    FilterChip(
                        selected = mode == "copy",
                        onClick = { mode = "copy" },
                        label = { Text("复制（保留源）") },
                    )
                }

                // Conflict strategy chips
                Text("同名文件处理", style = MaterialTheme.typography.labelMedium, color = ReelMuted)
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    CONFLICT_OPTIONS.forEach { (key, label) ->
                        FilterChip(
                            selected = onConflict == key,
                            onClick = { onConflict = key },
                            label = { Text(label) },
                        )
                    }
                }

                // Subdir template + quick presets
                OutlinedTextField(
                    value = subdirTemplate,
                    onValueChange = { subdirTemplate = it },
                    label = { Text("子目录模板（按分类分层）") },
                    placeholder = { Text("{{ .Tag }}") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    SUBDIR_PRESETS.forEach { (label, preset) ->
                        FilterChip(
                            selected = subdirTemplate == preset,
                            onClick = { subdirTemplate = preset },
                            label = { Text(label) },
                        )
                    }
                }

                OutlinedTextField(
                    value = template,
                    onValueChange = { template = it },
                    label = { Text("文件名模板") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                // Live destination preview box
                Surface(
                    color = ReelSurfaceVariant,
                    shape = RoundedCornerShape(10.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text("落盘示例", style = MaterialTheme.typography.labelSmall, color = ReelMuted)
                        Text(previewPath, style = MaterialTheme.typography.bodySmall, color = ReelAccent)
                    }
                }

                OutlinedTextField(
                    value = id,
                    onValueChange = {
                        id = it
                        err = ""
                    },
                    label = { Text("标识 ID（英文/数字）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )

                if (err.isNotBlank()) {
                    Text(err, color = ReelDanger, style = MaterialTheme.typography.labelSmall)
                }
            }
        },
        confirmButton = {
            Button(
                onClick = {
                    val cleanId = id.trim()
                    val cleanPath = path.trim()
                    if (cleanId.isEmpty()) {
                        err = "标识 ID 不能为空"
                        return@Button
                    }
                    if (cleanPath.isEmpty()) {
                        err = "目标路径不能为空"
                        return@Button
                    }
                    val finalName =
                        name.trim().ifBlank {
                            cleanPath.trimEnd('/').substringAfterLast('/').ifBlank { cleanId }
                        }
                    onSave(
                        initial?.id,
                        TargetConfigDto(
                            id = cleanId,
                            name = finalName,
                            path = cleanPath,
                            mode = mode,
                            onConflict = onConflict,
                            template = template.trim().ifBlank { "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}" },
                            subdirTemplate = subdirTemplate.trim(),
                        ),
                    )
                },
            ) {
                Text("保存")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消")
            }
        },
    )

    if (pickerOpen) {
        DirectoryPickerDialog(
            title = "选择整理目标目录",
            initialPath = path,
            onBrowse = onBrowseDirs,
            onMkdir = onMkdirDir,
            onChoose = { chosen ->
                path = chosen
                if (name.isBlank()) {
                    name = chosen.trimEnd('/').substringAfterLast('/')
                }
                pickerOpen = false
            },
            onDismiss = { pickerOpen = false },
        )
    }
}
