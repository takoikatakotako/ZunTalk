import Foundation

// MARK: - Lambda API Models

/// Lambda API Chat Request
///
/// モデルはサーバー側で決めるため送らない（サーバーの新旧どちらでも動くようにする）。
struct LambdaChatRequest: Codable {
    let messages: [ChatMessage]
    let maxTokens: Int?
}

/// Lambda API Chat Response
struct LambdaChatResponse: Codable {
    let message: ChatMessage
    let tokensUsed: Int
}

/// Lambda API Error Response
struct LambdaErrorResponse: Codable {
    let code: String
    let message: String
}
