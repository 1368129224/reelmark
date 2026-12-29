import SwiftUI

private let conflictOptions: [(key: String, label: String)] = [
    ("rename", "重命名 (1)"),
    ("suffix", "随机后缀"),
    ("skip", "跳过"),
    ("overwrite", "覆盖"),
]

private let subdirPresets: [(label: String, preset: String)] = [
    ("按分类(推荐)", "{{ .Tag }}"),
    ("日期/分类", "{{ .Date }}/{{ .Tag }}"),
    ("平铺根目录", ""),
]

// MARK: - Edit Source Sheet

struct EditSourceSheet: View {
    let initial: SourceConfigDto?
    let existingIds: Set<String>
    let onBrowseDirs: (String) async -> Result<DirBrowseResponse, Error>
    let onMkdirDir: (String, String) async -> Result<DirMkdirResponse, Error>
    let onSave: (String?, SourceConfigDto) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var id: String
    @State private var name: String
    @State private var path: String
    @State private var enabled: Bool
    @State private var excludeText: String
    @State private var err: String = ""
    @State private var pickerOpen: Bool = false

    private var isNew: Bool { initial == nil }

    init(
        initial: SourceConfigDto?,
        existingIds: Set<String>,
        onBrowseDirs: @escaping (String) async -> Result<DirBrowseResponse, Error>,
        onMkdirDir: @escaping (String, String) async -> Result<DirMkdirResponse, Error>,
        onSave: @escaping (String?, SourceConfigDto) -> Void
    ) {
        self.initial = initial
        self.existingIds = existingIds
        self.onBrowseDirs = onBrowseDirs
        self.onMkdirDir = onMkdirDir
        self.onSave = onSave

        var suggested = existingIds.count + 1
        while existingIds.contains("src\(suggested)") {
            suggested += 1
        }
        _id = State(initialValue: initial?.id ?? "src\(suggested)")
        _name = State(initialValue: initial?.name ?? "")
        _path = State(initialValue: initial?.path ?? "/media")
        _enabled = State(initialValue: initial?.enabled ?? true)
        _excludeText = State(initialValue: (initial?.exclude ?? ["@eaDir", ".*"]).joined(separator: ", "))
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    labeledField(title: "显示名称", placeholder: "如：新片库 / 走光目录", text: $name)
                    labeledField(title: "源目录路径（容器内）", placeholder: "/media/source2", text: $path)

                    Button {
                        pickerOpen = true
                    } label: {
                        Label("浏览 / 新建目录", systemImage: "folder")
                            .font(.subheadline.weight(.medium))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .foregroundColor(ReelTheme.textPrimary)
                            .overlay(
                                RoundedRectangle(cornerRadius: 10)
                                    .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                            )
                    }

                    Toggle("启用此源", isOn: $enabled)
                        .tint(ReelTheme.accent)
                        .padding(.vertical, 4)

                    labeledField(title: "标识 ID（英文/数字）", placeholder: "src1", text: $id)
                    labeledField(title: "排除规则（逗号分隔）", placeholder: "@eaDir, .*", text: $excludeText)

                    if !err.isEmpty {
                        Text(err)
                            .font(.caption)
                            .foregroundColor(ReelTheme.danger)
                    }
                }
                .padding(16)
            }
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle(isNew ? "添加源路径" : "编辑源路径")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("保存") {
                        save()
                    }
                }
            }
        }
        .sheet(isPresented: $pickerOpen) {
            DirectoryPickerSheet(
                title: "选择源目录",
                initialPath: path,
                onBrowse: onBrowseDirs,
                onMkdir: onMkdirDir
            ) { chosen in
                path = chosen
                if name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    name = lastPathSegment(chosen)
                }
            }
        }
        .preferredColorScheme(.dark)
    }

    private func save() {
        let cleanId = id.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleanId.isEmpty {
            err = "标识 ID 不能为空"
            return
        }
        if cleanPath.isEmpty {
            err = "目录路径不能为空"
            return
        }
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let derivedName = lastPathSegment(cleanPath)
        let finalName = !trimmedName.isEmpty ? trimmedName : (!derivedName.isEmpty ? derivedName : cleanId)
        let excludes = excludeText
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }

        onSave(
            initial?.id,
            SourceConfigDto(
                id: cleanId,
                name: finalName,
                path: cleanPath,
                enabled: enabled,
                exclude: excludes
            )
        )
        dismiss()
    }
}

// MARK: - Edit Target Sheet

struct EditTargetSheet: View {
    let initial: TargetConfigDto?
    let existingIds: Set<String>
    let onBrowseDirs: (String) async -> Result<DirBrowseResponse, Error>
    let onMkdirDir: (String, String) async -> Result<DirMkdirResponse, Error>
    let onSave: (String?, TargetConfigDto) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var id: String
    @State private var name: String
    @State private var path: String
    @State private var mode: String
    @State private var onConflict: String
    @State private var template: String
    @State private var subdirTemplate: String
    @State private var err: String = ""
    @State private var pickerOpen: Bool = false

    private var isNew: Bool { initial == nil }

    init(
        initial: TargetConfigDto?,
        existingIds: Set<String>,
        onBrowseDirs: @escaping (String) async -> Result<DirBrowseResponse, Error>,
        onMkdirDir: @escaping (String, String) async -> Result<DirMkdirResponse, Error>,
        onSave: @escaping (String?, TargetConfigDto) -> Void
    ) {
        self.initial = initial
        self.existingIds = existingIds
        self.onBrowseDirs = onBrowseDirs
        self.onMkdirDir = onMkdirDir
        self.onSave = onSave

        var suggested = existingIds.count + 1
        while existingIds.contains("dst\(suggested)") {
            suggested += 1
        }
        _id = State(initialValue: initial?.id ?? "dst\(suggested)")
        _name = State(initialValue: initial?.name ?? "")
        _path = State(initialValue: initial?.path ?? "/media/target1")
        _mode = State(initialValue: initial?.mode ?? "move")
        _onConflict = State(initialValue: initial?.onConflict ?? "rename")
        let tpl = initial?.template.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        _template = State(initialValue: tpl.isEmpty ? "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}" : tpl)
        _subdirTemplate = State(initialValue: initial?.subdirTemplate ?? "{{ .Tag }}")
    }

    private var previewPath: String {
        let trimmedSub = subdirTemplate.trimmingCharacters(in: .whitespacesAndNewlines)
        let previewSub: String
        switch trimmedSub {
        case "":
            previewSub = ""
        case "{{ .Tag }}":
            previewSub = "走光/"
        case "{{ .Date }}/{{ .Tag }}":
            previewSub = "2026-12-27/走光/"
        default:
            previewSub = "\(trimmedSub.trimmingCharacters(in: CharacterSet(charactersIn: "/")))/"
        }
        let base = path.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let prefix = base.isEmpty ? "" : "/\(base)"
        return "\(prefix)/\(previewSub)4星-走光-示例.mp4"
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    labeledField(title: "目标名称", placeholder: "如：整理库", text: $name)
                    labeledField(title: "目标根目录（只填库根）", placeholder: "/media/target1", text: $path)

                    Button {
                        pickerOpen = true
                    } label: {
                        Label("浏览 / 新建目标目录", systemImage: "folder")
                            .font(.subheadline.weight(.medium))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .foregroundColor(ReelTheme.textPrimary)
                            .overlay(
                                RoundedRectangle(cornerRadius: 10)
                                    .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                            )
                    }

                    // Mode
                    VStack(alignment: .leading, spacing: 6) {
                        Text("整理方式")
                            .font(.caption)
                            .foregroundColor(ReelTheme.muted)
                        HStack(spacing: 8) {
                            chipButton("移动（移走源文件）", selected: mode == "move") { mode = "move" }
                            chipButton("复制（保留源）", selected: mode == "copy") { mode = "copy" }
                        }
                    }

                    // Conflict
                    VStack(alignment: .leading, spacing: 6) {
                        Text("同名文件处理")
                            .font(.caption)
                            .foregroundColor(ReelTheme.muted)
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(conflictOptions, id: \.key) { opt in
                                    chipButton(opt.label, selected: onConflict == opt.key) {
                                        onConflict = opt.key
                                    }
                                }
                            }
                        }
                    }

                    // Subdir template + presets
                    labeledField(title: "子目录模板（按分类分层）", placeholder: "{{ .Tag }}", text: $subdirTemplate)
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(subdirPresets, id: \.label) { item in
                                chipButton(item.label, selected: subdirTemplate == item.preset) {
                                    subdirTemplate = item.preset
                                }
                            }
                        }
                    }

                    labeledField(title: "文件名模板", placeholder: "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}", text: $template)

                    // Live destination preview
                    VStack(alignment: .leading, spacing: 3) {
                        Text("落盘示例")
                            .font(.caption2)
                            .foregroundColor(ReelTheme.muted)
                        Text(previewPath)
                            .font(.caption)
                            .foregroundColor(ReelTheme.accent)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
                    .background(ReelTheme.surfaceVariant)
                    .cornerRadius(10)

                    labeledField(title: "标识 ID（英文/数字）", placeholder: "dst1", text: $id)

                    if !err.isEmpty {
                        Text(err)
                            .font(.caption)
                            .foregroundColor(ReelTheme.danger)
                    }
                }
                .padding(16)
            }
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle(isNew ? "添加整理目标" : "编辑整理目标")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("保存") {
                        save()
                    }
                }
            }
        }
        .sheet(isPresented: $pickerOpen) {
            DirectoryPickerSheet(
                title: "选择整理目标目录",
                initialPath: path,
                onBrowse: onBrowseDirs,
                onMkdir: onMkdirDir
            ) { chosen in
                path = chosen
                if name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    name = lastPathSegment(chosen)
                }
            }
        }
        .preferredColorScheme(.dark)
    }

    private func save() {
        let cleanId = id.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleanId.isEmpty {
            err = "标识 ID 不能为空"
            return
        }
        if cleanPath.isEmpty {
            err = "目标路径不能为空"
            return
        }
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let derivedName = lastPathSegment(cleanPath)
        let finalName = !trimmedName.isEmpty ? trimmedName : (!derivedName.isEmpty ? derivedName : cleanId)
        let cleanTemplate = template.trimmingCharacters(in: .whitespacesAndNewlines)

        onSave(
            initial?.id,
            TargetConfigDto(
                id: cleanId,
                name: finalName,
                path: cleanPath,
                mode: mode,
                onConflict: onConflict,
                template: cleanTemplate.isEmpty ? "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}" : cleanTemplate,
                subdirTemplate: subdirTemplate.trimmingCharacters(in: .whitespacesAndNewlines)
            )
        )
        dismiss()
    }
}

// MARK: - Shared Form Helpers

private func labeledField(title: String, placeholder: String, text: Binding<String>) -> some View {
    VStack(alignment: .leading, spacing: 5) {
        Text(title)
            .font(.caption)
            .foregroundColor(ReelTheme.muted)
        TextField(placeholder, text: text)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled(true)
            .padding(10)
            .background(ReelTheme.surfaceVariant)
            .cornerRadius(9)
            .foregroundColor(ReelTheme.textPrimary)
    }
}

private func chipButton(_ title: String, selected: Bool, action: @escaping () -> Void) -> some View {
    Button(action: action) {
        Text(title)
            .font(.caption.weight(selected ? .semibold : .medium))
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(selected ? ReelTheme.accent.opacity(0.24) : ReelTheme.surfaceVariant)
            .foregroundColor(selected ? ReelTheme.accent : ReelTheme.textPrimary)
            .overlay(
                Capsule()
                    .stroke(selected ? ReelTheme.accent : Color.clear, lineWidth: 1)
            )
            .clipShape(Capsule())
    }
    .buttonStyle(.plain)
}
