import FirebaseAnalytics

enum AnalyticsManager {
    static func log(_ event: AnalyticsEvent) {
        Analytics.logEvent(event.name, parameters: event.parameters)
    }
}
