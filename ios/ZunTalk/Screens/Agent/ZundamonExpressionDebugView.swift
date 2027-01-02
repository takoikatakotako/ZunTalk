import SwiftUI

/// ずんだもん3Dモデルの表情モーフ調整用画面。
struct ZundamonExpressionDebugView: View {
    @Environment(\.dismiss) private var dismiss

    @State private var expression: ZundamonExpression = .neutral
    @State private var speaking = false
    @State private var modelStatus: ZundamonModelStatus = .loading
    @State private var morphWeights = ZundamonExpression.neutral.morphWeights
    @State private var outputText = ""
    @State private var manualMorphScale: CGFloat = 1

    private let expressionOptions: [(label: String, value: ZundamonExpression)] = [
        ("idle", .idle),
        ("neutral", .neutral),
        ("thinking", .thinking),
        ("happy", .happy),
        ("sad", .sad),
        ("surprised", .surprised),
        ("troubled", .troubled)
    ]

    private let morphGroups: [(title: String, names: [String])] = [
        ("目", [
            "EA_blink", "EA_blink_L", "EA_blink_R", "EA_blink_smile", "EA_blink_smile_L", "EA_blink_smile_R",
            "EA_happy_eye", "EA_angry_eye", "EA_sad_eye", "EA_relaxed_eye", "EA_surprised_eye"
        ]),
        ("眉", ["EA_brow_happy", "EA_brow_angry", "EA_brow_sad", "EA_brow_relaxed", "EA_brow_surprised"]),
        ("口", [
            "EA_aa", "EA_ih", "EA_ou", "EA_ee", "EA_oh",
            "EA_happy_mouth", "EA_angry_mouth", "EA_sad_mouth", "EA_relaxed_mouth", "EA_surprised_mouth"
        ])
    ]

    var body: some View {
        VStack(spacing: 0) {
            ZStack {
                Color("call-background").opacity(0.3)
                Zundamon3DView(
                    expression: expression,
                    speaking: speaking,
                    appliesExpressionMorphs: false,
                    manualMorphWeights: activeMorphWeights,
                    manualMorphScale: manualMorphScale,
                    status: $modelStatus
                )
                .frame(maxWidth: .infinity, maxHeight: .infinity)

                if modelStatus == .loading {
                    ProgressView()
                }
            }
            .frame(height: 330)

            Divider()

            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    GroupBox("プリセット") {
                        VStack(alignment: .leading, spacing: 12) {
                            Picker("表情", selection: $expression) {
                                ForEach(expressionOptions, id: \.label) { option in
                                    Text(option.label).tag(option.value)
                                }
                            }
                            .pickerStyle(.menu)
                            .onChange(of: expression) { _, newValue in
                                syncSliders(with: newValue)
                            }

                            Toggle("口パク", isOn: $speaking)
                        }
                    }

                    GroupBox("モーフ倍率") {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(format: "%.1f", Double(manualMorphScale)))
                                .foregroundStyle(.secondary)
                                .monospacedDigit()
                            Slider(
                                value: Binding(
                                    get: { Double(manualMorphScale) },
                                    set: { manualMorphScale = CGFloat($0) }
                                ),
                                in: 1...8,
                                step: 0.5
                            )
                        }
                    }

                    HStack(spacing: 12) {
                        Button("モーフをリセット") {
                            morphWeights = expression.morphWeights
                            speaking = false
                            outputText = ""
                            manualMorphScale = 1
                        }
                        .buttonStyle(.bordered)

                        Button("決定") {
                            outputText = resultText
                        }
                        .buttonStyle(.borderedProminent)
                    }

                    if !outputText.isEmpty {
                        GroupBox("出力") {
                            Text(outputText)
                                .font(.footnote.monospaced())
                                .textSelection(.enabled)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }

                    ForEach(morphGroups, id: \.title) { group in
                        GroupBox(group.title) {
                            VStack(spacing: 12) {
                                ForEach(group.names, id: \.self) { name in
                                    morphSlider(name)
                                }
                            }
                        }
                    }

                    if !activeMorphWeights.isEmpty {
                        GroupBox("現在の調整値") {
                            Text(debugText)
                                .font(.footnote.monospaced())
                                .textSelection(.enabled)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .padding(16)
            }
        }
        .navigationTitle("表情確認")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button("閉じる") {
                    dismiss()
                }
            }
        }
    }

    private var activeMorphWeights: [String: CGFloat] {
        morphWeights.filter { $0.value > 0.001 }
    }

    private var debugText: String {
        activeMorphWeights
            .sorted { $0.key < $1.key }
            .map { "\($0.key): \(String(format: "%.2f", Double($0.value)))" }
            .joined(separator: "\n")
    }

    private var resultText: String {
        let expressionLabel = expressionOptions.first { $0.value == expression }?.label ?? "unknown"
        let morphText = debugText.isEmpty ? "なし" : debugText
        return """
        expression: \(expressionLabel)
        speaking: \(speaking)
        manualMorphScale: \(String(format: "%.1f", Double(manualMorphScale)))
        morphs:
        \(morphText)
        """
    }

    private func syncSliders(with expression: ZundamonExpression) {
        morphWeights = expression.morphWeights
        outputText = ""
    }

    private func morphSlider(_ name: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(name)
                Spacer()
                Text(String(format: "%.2f", Double(morphWeights[name, default: 0])))
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
            }
            Slider(
                value: Binding(
                    get: { Double(morphWeights[name, default: 0]) },
                    set: { morphWeights[name] = CGFloat($0) }
                ),
                in: 0...1,
                step: 0.01
            )
        }
    }
}

#Preview {
    NavigationStack {
        ZundamonExpressionDebugView()
    }
}
