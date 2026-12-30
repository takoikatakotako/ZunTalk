import Foundation

protocol TextGenerationRepository {
    /// 実際に使うモデルの種別（設定値と違い、フォールバック後のもの）。
    var modelType: AIModelType { get }
//    func generateResponse(userMessage: String) async throws -> String
    func generateResponse(inputs: [ChatMessage]) async throws -> String
}
