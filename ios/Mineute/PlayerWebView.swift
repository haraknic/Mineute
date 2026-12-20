import SwiftUI
import WebKit

/// The host provides its version of the Mineute player. No JS bridge, shared
/// cookies, file access, custom TLS handling or password storage is needed.
struct PlayerWebView: UIViewRepresentable {
    let host: MineuteHost
    @Binding var loading: Bool
    @Binding var failure: String?

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.allowsInlineMediaPlayback = true
        configuration.preferences.javaScriptCanOpenWindowsAutomatically = false
        let view = WKWebView(frame: .zero, configuration: configuration)
        view.navigationDelegate = context.coordinator
        view.allowsLinkPreview = false
        view.allowsBackForwardNavigationGestures = false
        view.scrollView.bounces = false
        view.scrollView.isMultipleTouchEnabled = true
        view.scrollView.delaysContentTouches = false
        view.isMultipleTouchEnabled = true
        view.load(URLRequest(url: host.url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 15))
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {}

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        view.navigationDelegate = nil
        view.stopLoading()
        view.loadHTMLString("", baseURL: nil)
    }

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate {
        private let player: PlayerWebView
        init(_ player: PlayerWebView) { self.player = player }

        private func fail(_ message: String) {
            player.loading = false
            player.failure = message
        }

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                     decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            let allowed = action.targetFrame?.isMainFrame == true &&
                action.request.httpMethod == "GET" && !action.shouldPerformDownload &&
                player.host.allowsNavigation(to: action.request.url)
            decisionHandler(allowed ? .allow : .cancel)
            if !allowed && action.targetFrame?.isMainFrame == true {
                fail("Mineute blocked a navigation away from the selected player.")
            }
        }

        func webView(_ webView: WKWebView, didReceiveServerRedirectForProvisionalNavigation navigation: WKNavigation!) {
            webView.stopLoading()
            fail("This address redirects. Enter the exact address shown by Mineute.")
        }

        func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse,
                     decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
            guard response.isForMainFrame,
                  let http = response.response as? HTTPURLResponse,
                  player.host.allowsNavigation(to: http.url),
                  http.statusCode == 200, http.mimeType == "text/html" else {
                decisionHandler(.cancel)
                fail("The selected address did not return a player page. Check the host and port.")
                return
            }
            decisionHandler(.allow)
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            player.loading = false
        }

        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            handle(error)
        }

        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            handle(error)
        }

        private func handle(_ error: Error) {
            guard (error as NSError).code != NSURLErrorCancelled else { return }
            let hint = player.host.isGlobal
                ? "Check the address and the host's HTTPS certificate."
                : "Check Local Network permission, the Wi-Fi subnet and the host firewall."
            fail(error.localizedDescription + "\n\n" + hint)
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
            fail("The player stopped. Reconnect to resume.")
        }
    }
}
