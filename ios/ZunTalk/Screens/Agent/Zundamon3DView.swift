import SwiftUI
import SceneKit
import UIKit

/// 3Dモデルの読み込み状態。
enum ZundamonModelStatus {
    case loading
    case loaded
    case failed
}

/// ずんだもんの3Dモデル（VRM=glb）を透明な `SCNView` で表示する。
///
/// 描画ループを確実に回すため、SCNView に delegate（SceneRig）を渡し、
/// その毎フレームコールバックで表情・口パク・まばたき・揺れのモーフを駆動する。
struct Zundamon3DView: View {
    var expression: ZundamonExpression
    var speaking: Bool
    var framing: ZundamonFraming = .face
    var appliesExpressionMorphs = true
    var manualMorphWeights: [String: CGFloat] = [:]
    var manualMorphScale: CGFloat = 1
    @Binding var status: ZundamonModelStatus

    @State private var scene: SCNScene?
    @State private var pov: SCNNode?
    @StateObject private var rig = SceneRig()

    var body: some View {
        Group {
            if let scene, let pov {
                TransparentSceneView(
                    scene: scene,
                    pointOfView: pov,
                    delegate: rig
                )
            } else {
                Color.clear
            }
        }
        .onAppear(perform: loadIfNeeded)
        .onChange(of: expression) { _, newValue in rig.expression = newValue }
        .onChange(of: speaking) { _, newValue in rig.speaking = newValue }
        .onChange(of: framing) { _, newValue in rig.framing = newValue }
        .onChange(of: appliesExpressionMorphs) { _, newValue in rig.appliesExpressionMorphs = newValue }
        .onChange(of: manualMorphWeights) { _, newValue in rig.manualMorphWeights = newValue }
        .onChange(of: manualMorphScale) { _, newValue in rig.manualMorphScale = newValue }
    }

    private func loadIfNeeded() {
        guard scene == nil else { return }
        let expr = expression
        let spk = speaking
        let framing = framing
        let appliesExpressionMorphs = appliesExpressionMorphs
        let morphWeights = manualMorphWeights
        let morphScale = manualMorphScale
        DispatchQueue.global(qos: .userInitiated).async {
            guard let url = Bundle.main.url(forResource: "zundamon", withExtension: "glb") else {
                print("⚠️ zundamon.glb が見つからないのだ")
                DispatchQueue.main.async { status = .failed }
                return
            }
            do {
                let model = try GLBLoader.loadScene(url: url)
                DispatchQueue.main.async {
                    model.scene.background.contents = UIColor.clear
                    let cam = Self.makeCamera(model, framing: framing)
                    model.scene.rootNode.addChildNode(cam)
                    rig.attach(to: model.scene)
                    rig.expression = expr
                    rig.speaking = spk
                    rig.framing = framing
                    rig.appliesExpressionMorphs = appliesExpressionMorphs
                    rig.manualMorphWeights = morphWeights
                    rig.manualMorphScale = morphScale
                    scene = model.scene
                    pov = cam
                    status = .loaded
                }
            } catch {
                print("⚠️ VRM 読み込みエラー: \(error)")
                DispatchQueue.main.async { status = .failed }
            }
        }
    }

    private static func makeCamera(_ model: GLBLoader.LoadedModel, framing: ZundamonFraming) -> SCNNode {
        let lo = model.min, hi = model.max
        let height = max(hi.y - lo.y, 0.01)
        let cx = (lo.x + hi.x) / 2
        let targetY: Float
        let distance: Float
        let fieldOfView: CGFloat
        switch framing {
        case .face:
            targetY = hi.y - height * 0.16 // 顔（目〜額）あたり。少し上を見て頭・耳まで入れる。
            distance = height * 0.72
            fieldOfView = 35
        case .fullBody:
            targetY = lo.y + height * 0.50
            distance = height * 1.82
            fieldOfView = 34
        }

        let cameraNode = SCNNode()
        let camera = SCNCamera()
        camera.fieldOfView = fieldOfView
        camera.zNear = 0.01
        camera.zFar = 100
        cameraNode.camera = camera
        // VRM 1.0 のモデルは +Z を向く。前面(max z)からさらに前へ置き、既定の向き（-Z）でモデルを見る。
        cameraNode.position = SCNVector3(cx, targetY, hi.z + distance)
        return cameraNode
    }
}

private struct TransparentSceneView: UIViewRepresentable {
    let scene: SCNScene
    let pointOfView: SCNNode
    let delegate: SCNSceneRendererDelegate

    func makeUIView(context: Context) -> SCNView {
        let view = SCNView(frame: .zero)
        view.backgroundColor = .clear
        view.isOpaque = false
        view.scene = scene
        view.pointOfView = pointOfView
        view.delegate = delegate
        view.rendersContinuously = true
        view.isPlaying = true
        view.allowsCameraControl = false
        view.autoenablesDefaultLighting = false
        return view
    }

    func updateUIView(_ view: SCNView, context: Context) {
        view.backgroundColor = .clear
        view.isOpaque = false
        if view.scene !== scene {
            view.scene = scene
        }
        if view.pointOfView !== pointOfView {
            view.pointOfView = pointOfView
        }
        view.delegate = delegate
        view.rendersContinuously = true
        view.isPlaying = true
    }
}

enum ZundamonFraming {
    case face
    case fullBody
}

/// SceneView の delegate 兼モーフ駆動リグ。毎フレーム呼ばれる `updateAtTime` で
/// 表情・口パク・まばたき・揺れを反映する（これにより連続描画も保証される）。
final class SceneRig: NSObject, SCNSceneRendererDelegate, ObservableObject {
    // 外から設定される望ましい状態（main から書き、render スレッドで読む）。
    var expression: ZundamonExpression = .idle
    var speaking = false
    var framing: ZundamonFraming = .face
    var appliesExpressionMorphs = true
    var manualMorphWeights: [String: CGFloat] = [:]
    var manualMorphScale: CGFloat = 1

    private struct NamedMorpher {
        let morpher: SCNMorpher
        let targetIndexByName: [String: Int]
    }

    private struct PoseNodeState {
        weak var node: SCNNode?
        let baseOrientation: simd_quatf
        let parentOrientation: simd_quatf
    }

    private var morphers: [NamedMorpher] = []
    private var upperBodyPoseNodes: [String: PoseNodeState] = [:]
    private weak var modelRoot: SCNNode?

    func attach(to scene: SCNScene) {
        morphers.removeAll()
        scene.rootNode.enumerateChildNodes { node, _ in
            if let m = node.morpher, !m.targets.isEmpty {
                let targetIndexByName = Dictionary(
                    uniqueKeysWithValues: m.targets.enumerated().compactMap { index, target in
                        target.name.map { ($0, index) }
                    }
                )
                self.morphers.append(NamedMorpher(
                    morpher: m,
                    targetIndexByName: targetIndexByName
                ))
            }
        }
        resetAllMorphs()
        modelRoot = scene.rootNode.childNode(withName: "modelRoot", recursively: false)
        let restParents = Dictionary(uniqueKeysWithValues: ["chest", "upperChest", "neck", "head"].compactMap { name in
            poseState(for: name, in: scene).map { (name, $0.parentOrientation) }
        })
        applyStandingPose(in: scene)
        captureUpperBodyPoseNodes(in: scene, restParents: restParents)
    }

    // 毎フレーム呼ばれる。
    func renderer(_ renderer: SCNSceneRenderer, updateAtTime time: TimeInterval) {
        applyBodyMotion(time: time)

        guard !morphers.isEmpty else { return }

        // 表情
        resetAllMorphs()
        if appliesExpressionMorphs {
            applyMorphs(expression.morphWeights)
        }
        applyMorphs(manualMorphWeights, scale: manualMorphScale)

        // 口パク（喋り中だけ「あ」の口を開閉）
        if speaking {
            let open = CGFloat(sin(time * 18) * 0.5 + 0.5) * 0.6
            setWeight(open, forTargetNamed: "EA_aa")
        }
    }

    /// 口の表情と口パクが重なると口が崩れるので、喋っている間は目と眉だけで感情を出す。
    private func applyMorphs(_ weights: [String: CGFloat], scale: CGFloat = 1) {
        for (name, weight) in weights where weight > 0 && !(speaking && name.hasSuffix("_mouth")) {
            setWeight(weight * scale, forTargetNamed: name)
        }
    }

    private func resetAllMorphs() {
        for namedMorpher in morphers {
            for index in namedMorpher.morpher.targets.indices {
                namedMorpher.morpher.setWeight(0, forTargetAt: index)
            }
        }
    }

    private func setWeight(_ weight: CGFloat, forTargetNamed name: String) {
        for namedMorpher in morphers {
            guard let index = namedMorpher.targetIndexByName[name] else { continue }
            namedMorpher.morpher.setWeight(weight, forTargetAt: index)
        }
    }

    private func applyBodyMotion(time: TimeInterval) {
        guard let modelRoot else { return }
        let talkBoost = speaking ? 1.0 : 0.0
        switch framing {
        case .face:
            modelRoot.position.y = Float(sin(time * 1.2) * 0.006)
            modelRoot.eulerAngles.x = Float(sin(time * 0.9) * 0.018)
            modelRoot.eulerAngles.y = Float(sin(time * 0.8) * 0.08)
            modelRoot.eulerAngles.z = Float(sin(time * 0.65) * 0.012)
        case .fullBody:
            // Keep the feet planted. Full-body idle motion should come from upper-body bones,
            // not from moving the root node vertically.
            modelRoot.position.y = 0
            modelRoot.eulerAngles = SCNVector3Zero
            applyUpperBodySway(time: time, talkBoost: talkBoost)
        }
    }

    private func applyUpperBodySway(time: TimeInterval, talkBoost: Double) {
        let bodySway = Float(sin(time * 0.78) * (0.035 + talkBoost * 0.010))
        let breath = Float(sin(time * 1.45) * (0.010 + talkBoost * 0.004))
        let nod = Float(sin(time * 0.92) * (0.012 + talkBoost * 0.006))

        applyPoseOffset("chest", x: breath, y: bodySway * 0.28, z: bodySway * 0.55)
        applyPoseOffset("upperChest", x: breath * 1.2, y: bodySway * 0.38, z: bodySway * 0.72)
        applyPoseOffset("neck", x: nod, y: -bodySway * 0.18, z: -bodySway * 0.25)
        applyPoseOffset("head", x: nod * 0.8, y: -bodySway * 0.22, z: -bodySway * 0.18)
    }

    private func applyPoseOffset(_ nodeName: String, x: Float, y: Float, z: Float) {
        guard let state = upperBodyPoseNodes[nodeName], let node = state.node else { return }
        node.simdOrientation = Self.localOrientation(rotation: simd_float3(x, y, z), state: state)
    }

    /// 腕を下ろした立ちポーズ。回転はモデル座標系（+Z が正面、+X が本人の左）で指定する。
    private func applyStandingPose(in scene: SCNScene) {
        let pose: [(name: String, rotation: simd_float3)] = [
            ("shoulder.L", simd_float3(0, 0, -0.12)),
            ("upper_arm.L", simd_float3(0.10, 0.08, -1.02)),
            ("lower_arm.L", simd_float3(0, 0, -0.12)),
            ("hand.L", simd_float3(0, 0, 0.10)),
            ("shoulder.R", simd_float3(0, 0, 0.12)),
            ("upper_arm.R", simd_float3(0.10, -0.08, 1.02)),
            ("lower_arm.R", simd_float3(0, 0, 0.12)),
            ("hand.R", simd_float3(0, 0, -0.10)),
            ("chest", simd_float3(0.03, 0, 0)),
            ("upperChest", simd_float3(0.04, 0, 0))
        ]
        // 親を回す前の向きを基準にするため、全ボーンの状態を先に取る。
        let states = pose.compactMap { bone in
            poseState(for: bone.name, in: scene).map { (state: $0, rotation: bone.rotation) }
        }
        for (state, rotation) in states {
            state.node?.simdOrientation = Self.localOrientation(rotation: rotation, state: state)
        }
    }

    /// 上半身の揺れの基準にする向きを覚える。`restParents` は立ちポーズを付ける前の親の向き。
    private func captureUpperBodyPoseNodes(in scene: SCNScene, restParents: [String: simd_quatf]) {
        upperBodyPoseNodes.removeAll()
        for (name, parent) in restParents {
            guard let node = scene.rootNode.childNode(withName: name, recursively: true) else { continue }
            upperBodyPoseNodes[name] = PoseNodeState(
                node: node,
                baseOrientation: node.simdOrientation,
                parentOrientation: parent
            )
        }
    }

    private func poseState(for name: String, in scene: SCNScene) -> PoseNodeState? {
        guard let node = scene.rootNode.childNode(withName: name, recursively: true) else { return nil }
        return PoseNodeState(
            node: node,
            baseOrientation: node.simdOrientation,
            parentOrientation: node.parent?.simdWorldOrientation ?? simd_quatf(ix: 0, iy: 0, iz: 0, r: 1)
        )
    }

    /// モデル座標系での回転を、ボーン固有の初期の向きを保ったままローカルの向きに変換する。
    private static func localOrientation(rotation: simd_float3, state: PoseNodeState) -> simd_quatf {
        let quaternion = simd_quatf(angle: rotation.z, axis: simd_float3(0, 0, 1))
            * simd_quatf(angle: rotation.y, axis: simd_float3(0, 1, 0))
            * simd_quatf(angle: rotation.x, axis: simd_float3(1, 0, 0))
        return state.parentOrientation.inverse * quaternion * state.parentOrientation * state.baseOrientation
    }
}
